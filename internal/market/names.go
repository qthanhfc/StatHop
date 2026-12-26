package market

// names has the full names of well-known coins. Binance reports only symbols.
var names = map[string]string{
	"AAVE": "Aave", "ADA": "Cardano", "ALGO": "Algorand", "APT": "Aptos", "AR": "Arweave", "ARB": "Arbitrum",
	"ATOM": "Cosmos", "AVAX": "Avalanche", "AXS": "Axie Infinity", "BCH": "Bitcoin Cash", "BONK": "Bonk",
	"BTC": "Bitcoin", "CAKE": "PancakeSwap", "CHZ": "Chiliz", "COMP": "Compound", "CRV": "Curve", "DOGE": "Dogecoin",
	"DOT": "Polkadot", "DYDX": "dYdX", "EGLD": "MultiversX", "ENA": "Ethena", "ENS": "Ethereum Name Service", "ETC": "Ethereum Classic",
	"ETH": "Ethereum", "EUR": "Euro", "FDUSD": "First Digital USD", "FET": "ASI Alliance", "FIL": "Filecoin", "FLOKI": "Floki",
	"GALA": "Gala", "GRT": "The Graph", "HBAR": "Hedera", "HYPE": "Hyperliquid", "ICP": "Internet Computer", "IMX": "Immutable", "INJ": "Injective",
	"JTO": "Jito", "JUP": "Jupiter", "KAVA": "Kava", "KSM": "Kusama", "LDO": "Lido DAO",
	"LINK": "Chainlink", "LTC": "Litecoin", "MANA": "Decentraland", "NEAR": "NEAR Protocol", "NEO": "Neo", "NOT": "Notcoin",
	"ONDO": "Ondo", "OP": "Optimism", "ORDI": "Ordinals", "PAXG": "PAX Gold", "PENDLE": "Pendle", "PEPE": "Pepe",
	"POL": "Polygon", "PYTH": "Pyth Network", "QNT": "Quant", "RENDER": "Render", "RLUSD": "Ripple USD", "RUNE": "THORChain", "SAND": "The Sandbox",
	"SEI": "Sei", "SHIB": "Shiba Inu", "SOL": "Solana", "STRK": "Starknet", "STX": "Stacks", "SUI": "Sui",
	"SUSHI": "SushiSwap", "TAO": "Bittensor", "THETA": "Theta Network", "TIA": "Celestia", "TON": "Toncoin", "TRUMP": "Official Trump",
	"TRX": "TRON", "UNI": "Uniswap", "USDC": "USD Coin", "VET": "VeChain", "WIF": "dogwifhat", "WLD": "Worldcoin",
	"XLM": "Stellar", "XTZ": "Tezos", "YFI": "yearn.finance", "ZEC": "Zcash", "ZK": "ZKsync", "ZRO": "LayerZero",
}
