from pathlib import Path

BASE_DIR = Path(__file__).resolve().parent
DATA_PATH = BASE_DIR / "data" / "transactions.csv"
MODEL_PATH = BASE_DIR / "artifacts" / "model.txt"
XGB_MODEL_PATH = BASE_DIR / "artifacts" / "xgb_model.json"

SERVICE_NAME = "ml-classifier"
DEFAULT_HOST = "0.0.0.0"
DEFAULT_PORT = 8000
MODEL_BACKEND_XGBOOST = "xgboost"
MODEL_BACKEND_LIGHTGBM = "lightgbm"
DEFAULT_MODEL_BACKEND = MODEL_BACKEND_XGBOOST
CHANNEL_ECOM = "ECOM"
DEFAULT_MCC_TIER = 1

DEFAULT_DATASET_ROWS = 60_000
DEFAULT_SEED = 42

FEATURE_NAMES = [
    "amount_minor",
    "is_ecom",
    "mcc_risk_tier",
    "swipes_10m",
    "spend_1h_minor",
    "hour_of_day",
    "amount_to_1h_ratio",
]

# Maps common ISO 18245 MCC codes to risk tiers (0=low, 1=medium, 2=high).
MCC_RISK_TIER_MAP = {
    "5411": 0,  # Grocery
    "5812": 0,  # Restaurants
    "5541": 0,  # Gas stations
    "5912": 0,  # Pharmacies
    "5732": 1,  # Electronics
    "4511": 1,  # Airlines / Travel
    "7011": 1,  # Hotels
    "5311": 1,  # Department stores
    "5944": 2,  # Jewelry / Watches
    "5999": 2,  # Miscellaneous digital/retail
    "5967": 2,  # Direct marketing
    "6051": 2,  # Quasi-cash / Crypto
}
