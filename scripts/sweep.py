#!/usr/bin/env python3
"""Capture raw mainnet payloads of many accounts for the sweep test.

Usage:
    sweep.py <out dir> [accounts] [websocket seconds]

Writes <out>/info/<request type>/NNN.json and <out>/ws/<channel>/NNN.json.
Accounts come from the HLP vault, its child vaults and recent traders, so
the payloads include liquidations, vault transfers and builder dex orders.
"""
import json
import os
import sys
import time
import urllib.error
import urllib.request

INFO_URL = "https://api.hyperliquid.xyz/info"
WS_URL = "wss://api.hyperliquid.xyz/ws"
HLP = "0xdfc24b077bc1425ad1dea75bcb6f8158e10df303"
DAY_MS = 86400000
# The info endpoint allows 1200 weight per minute and most requests weigh 20.
REQUEST_PAUSE_SECONDS = 1.0
RATE_LIMIT_PAUSE_SECONDS = 20
MAX_MESSAGES_PER_CHANNEL = 300

USER_REQUESTS = [
    "clearinghouseState", "spotClearinghouseState", "openOrders", "frontendOpenOrders", "userFills",
    "historicalOrders", "userFees", "delegatorSummary", "delegations", "delegatorRewards", "delegatorHistory",
    "referral", "subAccounts", "userToMultiSigSigners", "userTwapSliceFills", "spotDeployState", "portfolio",
    "userVaultEquities", "borrowLendUserState", "userRateLimit", "userRole", "extraAgents", "twapHistory",
    "subAccounts2", "leadingVaults", "legalCheck",
]
USER_CHANNELS = [
    "orderUpdates", "userEvents", "userFills", "openOrders", "clearinghouseState", "spotState", "webData3",
    "twapStates", "userFundings", "userNonFundingLedgerUpdates", "userTwapSliceFills", "userTwapHistory",
    "allDexsClearinghouseState", "userHistoricalOrders",
]


class Sweep:
    def __init__(self, out):
        self.out = out
        self.count = {}

    def post(self, body):
        while True:
            req = urllib.request.Request(
                INFO_URL, data=json.dumps(body).encode(), headers={"Content-Type": "application/json"}
            )
            try:
                with urllib.request.urlopen(req, timeout=40) as resp:
                    return resp.read().decode()
            except urllib.error.HTTPError as err:
                if err.code != 429:
                    raise
                time.sleep(RATE_LIMIT_PAUSE_SECONDS)

    def write(self, kind, name, raw):
        directory = os.path.join(self.out, kind, name)
        os.makedirs(directory, exist_ok=True)
        n = self.count.get((kind, name), 0)
        self.count[(kind, name)] = n + 1
        with open(os.path.join(directory, "%03d.json" % n), "w") as f:
            f.write(raw)

    def info(self, body):
        time.sleep(REQUEST_PAUSE_SECONDS)
        raw = self.post(body)
        self.write("info", body["type"], raw)
        return json.loads(raw)

    def market(self):
        now = int(time.time() * 1000)
        dexs = [d["name"] for d in self.info({"type": "perpDexs"}) if d]
        spot = self.info({"type": "spotMeta"})
        coins = ["BTC", "ETH", "HYPE", "@107", "@142"]
        for body in (
            {"type": "meta"}, {"type": "allPerpMetas"}, {"type": "metaAndAssetCtxs"},
            {"type": "spotMetaAndAssetCtxs"}, {"type": "perpDeployAuctionStatus"}, {"type": "outcomeMeta"},
            {"type": "fundingHistory", "coin": "BTC", "startTime": now - DAY_MS},
            {"type": "l2Book", "coin": "BTC"}, {"type": "l2Book", "coin": "@107"},
            {"type": "candleSnapshot", "req": {"coin": "BTC", "interval": "1h", "startTime": now - DAY_MS, "endTime": now}},
            {"type": "allBorrowLendReserveStates"}, {"type": "predictedFundings"},
            {"type": "spotPairDeployAuctionStatus"}, {"type": "validatorSummaries"}, {"type": "exchangeStatus"},
            {"type": "maxMarketOrderNtls"}, {"type": "usdcRouting"}, {"type": "gossipRootIps"},
        ):
            self.info(body)
        for dex in dexs[:4]:
            meta = self.info({"type": "meta", "dex": dex})
            self.info({"type": "metaAndAssetCtxs", "dex": dex})
            self.info({"type": "perpDexLimits", "dex": dex})
            self.info({"type": "perpDexStatus", "dex": dex})
            coin = meta["universe"][0]["name"]
            coins.append(coin)
            self.info({"type": "perpAnnotation", "coin": coin})
        for token in spot["tokens"][:3] + spot["tokens"][150:153]:
            self.info({"type": "tokenDetails", "tokenId": token["tokenId"]})
        return dexs, coins

    def users(self, coins, limit):
        vault = self.info({"type": "vaultDetails", "vaultAddress": HLP})
        users = [HLP] + vault["relationship"]["data"]["childAddresses"][:3]
        users += [f["user"] for f in vault["followers"][:2]]
        for coin in coins:
            for trade in self.info({"type": "recentTrades", "coin": coin}):
                for user in trade["users"]:
                    if user not in users:
                        users.append(user)
        return users[:limit]

    def account(self, user, dexs):
        now = int(time.time() * 1000)
        for request in USER_REQUESTS:
            data = self.info({"type": request, "user": user})
            if request == "historicalOrders" and data:
                self.info({"type": "orderStatus", "user": user, "oid": data[0]["order"]["oid"]})
        self.info({"type": "userFillsByTime", "user": user, "startTime": now - 30 * DAY_MS, "aggregateByTime": True})
        self.info({"type": "userFunding", "user": user, "startTime": now - 30 * DAY_MS})
        self.info({"type": "userNonFundingLedgerUpdates", "user": user, "startTime": 0})
        self.info({"type": "activeAssetData", "user": user, "coin": "BTC"})
        self.info({"type": "userTwapSliceFillsByTime", "user": user, "startTime": now - 30 * DAY_MS})
        self.info({"type": "preTransferCheck", "user": user, "source": HLP})
        self.info({"type": "vaultDetails", "vaultAddress": HLP, "user": user})
        for dex in dexs[:1]:
            self.info({"type": "clearinghouseState", "user": user, "dex": dex})

    def websocket(self, users, seconds):
        import websocket

        conn = websocket.create_connection(WS_URL, timeout=15)
        try:
            # The server allows user subscriptions for 10 accounts per connection.
            for user in users[:9]:
                for channel in USER_CHANNELS:
                    conn.send(json.dumps({"method": "subscribe", "subscription": {"type": channel, "user": user}}))
                conn.send(json.dumps(
                    {"method": "subscribe", "subscription": {"type": "activeAssetData", "user": user, "coin": "BTC"}}
                ))
            for channel in ("assetCtxs", "spotAssetCtxs"):
                conn.send(json.dumps({"method": "subscribe", "subscription": {"type": channel}}))
            deadline = time.time() + seconds
            while time.time() < deadline:
                try:
                    msg = json.loads(conn.recv())
                except websocket.WebSocketTimeoutException:
                    conn.send(json.dumps({"method": "ping"}))
                    continue
                channel = msg.get("channel")
                if channel in ("subscriptionResponse", "pong", "error"):
                    continue
                if self.count.get(("ws", channel), 0) < MAX_MESSAGES_PER_CHANNEL:
                    self.write("ws", channel, json.dumps(msg["data"]))
        finally:
            conn.close()


def main():
    if len(sys.argv) < 2:
        sys.exit(__doc__)
    sweep = Sweep(sys.argv[1])
    accounts = int(sys.argv[2]) if len(sys.argv) > 2 else 12
    seconds = int(sys.argv[3]) if len(sys.argv) > 3 else 90
    dexs, coins = sweep.market()
    users = sweep.users(coins, accounts)
    # The most active recent traders are the ones that produce order updates.
    sweep.websocket(users[::-1], seconds)
    for user in users:
        sweep.account(user, dexs)


if __name__ == "__main__":
    main()
