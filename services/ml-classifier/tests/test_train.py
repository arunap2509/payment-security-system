from train import train_and_compare


def test_train_and_compare_produces_high_auc_models(tmp_path):
    metrics = train_and_compare(
        n_rows=5_000,
        seed=42,
        lgb_path=tmp_path / "model.txt",
        xgb_path=tmp_path / "xgb_model.json",
    )
    assert metrics["lightgbm"]["roc_auc"] > 0.95
    assert metrics["lightgbm"]["pr_auc"] > 0.70
    assert metrics["xgboost"]["roc_auc"] > 0.95
    assert metrics["xgboost"]["pr_auc"] > 0.70
    assert (tmp_path / "model.txt").exists()
    assert (tmp_path / "xgb_model.json").exists()
