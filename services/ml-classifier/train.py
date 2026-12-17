"""Train and compare bounded LightGBM and XGBoost fraud classifiers on the same split."""

from __future__ import annotations

import time
from pathlib import Path

import lightgbm as lgb
import numpy as np
import xgboost as xgb
from sklearn.metrics import average_precision_score, roc_auc_score
from sklearn.model_selection import train_test_split

from constants import (
    DEFAULT_DATASET_ROWS,
    DEFAULT_SEED,
    FEATURE_NAMES,
    MODEL_PATH,
    XGB_MODEL_PATH,
)
from dataset import generate_dataset


def _evaluate(name: str, y_val: np.ndarray, val_probs: np.ndarray, p99_ms: float) -> dict[str, float]:
    roc_auc = float(roc_auc_score(y_val, val_probs))
    pr_auc = float(average_precision_score(y_val, val_probs))
    scores = np.rint(val_probs * 100).astype(int)
    n_approve = int((scores < 50).sum())
    n_gray = int(((scores >= 50) & (scores <= 80)).sum())
    n_decline = int((scores >= 81).sum())

    print(
        f"[{name}] ROC-AUC={roc_auc:.4f} | PR-AUC={pr_auc:.4f} | "
        f"1-row P99={p99_ms:.3f}ms | buckets (<50/50-80/>=81)={n_approve}/{n_gray}/{n_decline}"
    )
    return {"roc_auc": roc_auc, "pr_auc": pr_auc, "p99_ms": p99_ms}


def _benchmark_single_row(predict_fn, X_sample: np.ndarray, runs: int = 200) -> float:
    latencies_ms = []
    for i in range(runs):
        row = X_sample[i : i + 1]
        t0 = time.perf_counter()
        predict_fn(row)
        latencies_ms.append((time.perf_counter() - t0) * 1000.0)
    return float(np.percentile(latencies_ms, 99))


def train_and_compare(
    n_rows: int = DEFAULT_DATASET_ROWS,
    seed: int = DEFAULT_SEED,
    lgb_path: Path = MODEL_PATH,
    xgb_path: Path = XGB_MODEL_PATH,
) -> dict[str, dict[str, float]]:
    """Train both LightGBM and XGBoost on the same stratified split and compare metrics."""
    X, y, summary = generate_dataset(n_rows=n_rows, seed=seed)
    X_train, X_val, y_train, y_val = train_test_split(
        X, y, test_size=0.2, random_state=seed, stratify=y
    )
    print(f"Dataset: {summary.total_rows} rows (fraud={summary.fraud_rows}, {summary.fraud_rate:.2%})")

    # 1. LightGBM (Leaf-wise)
    train_ds = lgb.Dataset(X_train, label=y_train, feature_name=FEATURE_NAMES)
    val_ds = lgb.Dataset(X_val, label=y_val, feature_name=FEATURE_NAMES, reference=train_ds)
    lgb_booster = lgb.train(
        {
            "objective": "binary",
            "metric": "binary_logloss",
            "boosting_type": "gbdt",
            "num_leaves": 15,
            "min_data_in_leaf": 50,
            "learning_rate": 0.05,
            "feature_fraction": 0.9,
            "verbose": -1,
            "seed": seed,
        },
        train_ds,
        num_boost_round=400,
        valid_sets=[val_ds],
        callbacks=[lgb.early_stopping(stopping_rounds=25, verbose=False)],
    )
    lgb_probs = lgb_booster.predict(X_val, num_iteration=lgb_booster.best_iteration)
    lgb_p99 = _benchmark_single_row(
        lambda r: lgb_booster.predict(r, num_iteration=lgb_booster.best_iteration),
        X_val,
    )
    lgb_path.parent.mkdir(parents=True, exist_ok=True)
    lgb_booster.save_model(str(lgb_path), num_iteration=lgb_booster.best_iteration)
    lgb_metrics = _evaluate(f"LightGBM@{lgb_booster.best_iteration}", y_val, lgb_probs, lgb_p99)

    # 2. XGBoost (Level-wise)
    dtrain = xgb.DMatrix(X_train, label=y_train, feature_names=FEATURE_NAMES)
    dval = xgb.DMatrix(X_val, label=y_val, feature_names=FEATURE_NAMES)
    xgb_booster = xgb.train(
        {
            "objective": "binary:logistic",
            "eval_metric": "logloss",
            "max_depth": 4,
            "min_child_weight": 5,
            "eta": 0.05,
            "subsample": 0.9,
            "colsample_bytree": 0.9,
            "tree_method": "hist",
            "seed": seed,
        },
        dtrain,
        num_boost_round=400,
        evals=[(dval, "val")],
        early_stopping_rounds=25,
        verbose_eval=False,
    )
    best_iter = xgb_booster.best_iteration + 1
    xgb_probs = xgb_booster.predict(dval, iteration_range=(0, best_iter))
    xgb_p99 = _benchmark_single_row(
        lambda r: xgb_booster.inplace_predict(r),
        X_val,
    )
    xgb_path.parent.mkdir(parents=True, exist_ok=True)
    xgb_booster.save_model(str(xgb_path))
    xgb_metrics = _evaluate(f"XGBoost@{best_iter}", y_val, xgb_probs, xgb_p99)

    return {"lightgbm": lgb_metrics, "xgboost": xgb_metrics}


if __name__ == "__main__":
    train_and_compare()
