"""Sparkov-style synthetic payment transaction generator aligned with decision-router features."""

from __future__ import annotations

import csv
from dataclasses import dataclass
from pathlib import Path

import numpy as np

from constants import DATA_PATH, DEFAULT_DATASET_ROWS, DEFAULT_SEED, FEATURE_NAMES


@dataclass(frozen=True)
class DatasetSummary:
    total_rows: int
    fraud_rows: int
    fraud_rate: float
    normal_rows: int
    gray_zone_rows: int
    clear_fraud_rows: int


def generate_dataset(
    n_rows: int = DEFAULT_DATASET_ROWS,
    seed: int = DEFAULT_SEED,
    output_csv: Path | None = DATA_PATH,
) -> tuple[np.ndarray, np.ndarray, DatasetSummary]:
    """Generate Sparkov-style Zero-PII card transactions with normal, gray-zone, and fraud regimes."""
    rng = np.random.default_rng(seed)

    # Regime allocation: 94% normal, 4.5% borderline gray-zone, 1.5% clear fraud.
    n_normal = int(round(n_rows * 0.94))
    n_gray = int(round(n_rows * 0.045))
    n_fraud = n_rows - n_normal - n_gray

    # 1. Normal everyday cardholder swipes (low velocity, daytime bias, POS-heavy).
    norm_ecom = rng.binomial(1, 0.28, size=n_normal)
    norm_mcc = rng.choice([0, 1, 2], size=n_normal, p=[0.72, 0.23, 0.05])
    norm_amt = np.where(
        norm_ecom == 0,
        np.exp(rng.normal(np.log(3200), 0.75, size=n_normal)),
        np.exp(rng.normal(np.log(6500), 0.85, size=n_normal)),
    )
    norm_amt = np.clip(np.round(norm_amt), 200, 65_000).astype(np.int64)
    norm_swipes = rng.choice([1, 2, 3], size=n_normal, p=[0.78, 0.18, 0.04])
    norm_prior_spend = rng.integers(0, 15_000, size=n_normal) * (norm_swipes > 1)
    norm_spend_1h = norm_amt + norm_prior_spend
    norm_hour = rng.choice(24, size=n_normal, p=_daytime_probs())
    norm_label = np.zeros(n_normal, dtype=np.int64)

    # 2. Gray-zone borderline swipes (high-value ECOM travel/electronics or 3-swipe bursts, noisy ~52% fraud).
    gray_ecom = rng.binomial(1, 0.80, size=n_gray)
    gray_mcc = rng.choice([0, 1, 2], size=n_gray, p=[0.10, 0.55, 0.35])
    gray_amt = np.round(np.exp(rng.normal(np.log(75_000), 0.55, size=n_gray))).astype(np.int64)
    gray_amt = np.clip(gray_amt, 25_000, 220_000)
    gray_swipes = rng.choice([2, 3, 4], size=n_gray, p=[0.35, 0.45, 0.20])
    gray_spend_1h = gray_amt + rng.integers(10_000, 120_000, size=n_gray)
    gray_hour = rng.integers(0, 24, size=n_gray)
    gray_fraud_prob = np.clip(
        0.35 + 0.15 * gray_ecom + 0.10 * (gray_mcc == 2) + 0.10 * (gray_swipes >= 3),
        0.35,
        0.72,
    )
    gray_label = rng.binomial(1, gray_fraud_prob).astype(np.int64)

    # 3. Clear fraud (half card-testing velocity bursts, half high-value nighttime ECOM takeovers).
    n_burst = n_fraud // 2
    n_takeover = n_fraud - n_burst

    burst_ecom = np.ones(n_burst, dtype=np.int64)
    burst_mcc = rng.choice([1, 2], size=n_burst, p=[0.35, 0.65])
    burst_amt = rng.integers(100, 8_500, size=n_burst)
    burst_swipes = rng.choice([4, 5], size=n_burst, p=[0.45, 0.55])
    burst_spend_1h = burst_amt * burst_swipes + rng.integers(5_000, 40_000, size=n_burst)
    burst_hour = rng.choice([0, 1, 2, 3, 4, 22, 23], size=n_burst)

    take_ecom = rng.binomial(1, 0.92, size=n_takeover)
    take_mcc = rng.choice([1, 2], size=n_takeover, p=[0.20, 0.80])
    take_amt = rng.integers(120_000, 480_000, size=n_takeover)
    take_swipes = rng.choice([3, 4, 5], size=n_takeover, p=[0.30, 0.40, 0.30])
    take_spend_1h = take_amt + rng.integers(40_000, 250_000, size=n_takeover)
    take_hour = rng.choice([0, 1, 2, 3, 4, 5, 23], size=n_takeover)

    fraud_ecom = np.concatenate([burst_ecom, take_ecom])
    fraud_mcc = np.concatenate([burst_mcc, take_mcc])
    fraud_amt = np.concatenate([burst_amt, take_amt])
    fraud_swipes = np.concatenate([burst_swipes, take_swipes])
    fraud_spend_1h = np.concatenate([burst_spend_1h, take_spend_1h])
    fraud_hour = np.concatenate([burst_hour, take_hour])
    fraud_label = np.ones(n_fraud, dtype=np.int64)

    # Combine and shuffle deterministically.
    amount_minor = np.concatenate([norm_amt, gray_amt, fraud_amt])
    is_ecom = np.concatenate([norm_ecom, gray_ecom, fraud_ecom])
    mcc_risk_tier = np.concatenate([norm_mcc, gray_mcc, fraud_mcc])
    swipes_10m = np.concatenate([norm_swipes, gray_swipes, fraud_swipes])
    spend_1h_minor = np.concatenate([norm_spend_1h, gray_spend_1h, fraud_spend_1h])
    hour_of_day = np.concatenate([norm_hour, gray_hour, fraud_hour])
    amount_to_1h_ratio = np.round(amount_minor / np.maximum(spend_1h_minor, 1), 6)
    y = np.concatenate([norm_label, gray_label, fraud_label])

    X = np.column_stack(
        [
            amount_minor,
            is_ecom,
            mcc_risk_tier,
            swipes_10m,
            spend_1h_minor,
            hour_of_day,
            amount_to_1h_ratio,
        ]
    ).astype(np.float64)

    perm = rng.permutation(n_rows)
    X = X[perm]
    y = y[perm]

    if output_csv is not None:
        output_csv.parent.mkdir(parents=True, exist_ok=True)
        with output_csv.open("w", newline="") as f:
            writer = csv.writer(f)
            writer.writerow([*FEATURE_NAMES, "is_fraud"])
            for row, label in zip(X, y):
                writer.writerow(
                    [
                        int(row[0]),
                        int(row[1]),
                        int(row[2]),
                        int(row[3]),
                        int(row[4]),
                        int(row[5]),
                        f"{row[6]:.6f}",
                        int(label),
                    ]
                )

    fraud_count = int(y.sum())
    summary = DatasetSummary(
        total_rows=n_rows,
        fraud_rows=fraud_count,
        fraud_rate=fraud_count / n_rows,
        normal_rows=n_normal,
        gray_zone_rows=n_gray,
        clear_fraud_rows=n_fraud,
    )
    return X, y, summary


def _daytime_probs() -> np.ndarray:
    weights = np.array(
        [
            1, 1, 1, 1, 1, 2, 3, 5, 7, 8, 9, 10,
            10, 9, 9, 8, 8, 9, 9, 8, 6, 4, 3, 2,
        ],
        dtype=np.float64,
    )
    return weights / weights.sum()


if __name__ == "__main__":
    _, _, stats = generate_dataset()
    print(
        f"Generated {stats.total_rows} rows -> {DATA_PATH} "
        f"(fraud={stats.fraud_rows}, rate={stats.fraud_rate:.2%}, "
        f"normal={stats.normal_rows}, gray_zone={stats.gray_zone_rows}, clear_fraud={stats.clear_fraud_rows})"
    )
