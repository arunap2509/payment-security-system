import numpy as np

from constants import FEATURE_NAMES
from dataset import generate_dataset


def test_generate_dataset_schema_and_balance(tmp_path):
    csv_path = tmp_path / "tx.csv"
    X, y, summary = generate_dataset(n_rows=10_000, seed=42, output_csv=csv_path)

    assert X.shape == (10_000, len(FEATURE_NAMES))
    assert y.shape == (10_000,)
    assert not np.isnan(X).any()
    assert 0.02 <= summary.fraud_rate <= 0.06
    assert set(np.unique(X[:, 1])).issubset({0.0, 1.0})
    assert set(np.unique(X[:, 2])).issubset({0.0, 1.0, 2.0})
    assert (X[:, 5] >= 0).all() and (X[:, 5] <= 23).all()
    assert csv_path.exists()
