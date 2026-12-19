# NEXELYTH Marketplace

> 虛擬資產競拍與交易平台｜React + TypeScript + Go + Gin + Neon PostgreSQL  
> **開發進度更新：2026-11-22**

NEXELYTH Marketplace 是面向遊戲玩家的 Web 虛擬資產交易平台，整合會員登入、物品背包、拍賣競價、錢包資金保留與成交結算。後端透過 PostgreSQL Transaction 與 Row-Level Locking 維持交易一致性，前端使用 SSE 即時同步拍賣資訊。

**目前狀態：核心拍賣交易流程已完成，單筆成交與金流核對通過；正進入多人競標、資金釋放與自動結算整合測試。**

## 01｜目前開發進度

### 已完成

- **帳號與資產**：Email 註冊／登入、JWT + HttpOnly Cookie、背包物品與所有權管理。
- **拍賣交易**：商品刊登、競標出價、最高價與出價紀錄、截止時間及最低加價驗證。
- **錢包金流**：競標資金保留（`BID_HOLD`）、被超越時的釋放邏輯（`BID_RELEASE`）、成交入帳（`SALE`）及交易流水。
- **即時競標**：`AuctionEventHub`、`GET /auctions/:id/stream`、出價成功後發布 `auction.bid.updated`；React `EventSource` 搭配 TanStack Query 更新畫面。
- **成交結算**：`SettleAuctionWithResult()` 處理成交收款、保留金結算、物品所有權轉移及重複結算防護。
- **收款錢包**：新帳號註冊時建立 0 G 錢包，刊登前會檢查賣家錢包。遷移 `000018_backfill_account_wallets` 為舊帳號補建缺少的錢包，保留既有餘額。
- **背景任務**：Auction Worker 啟動即掃描，之後每 5 秒掃描到期拍賣，每頁處理最多 100 筆，同一輪繼續處理下一頁。
- **錢包介面**：顯示可動用餘額、競標保留金與資金合計；保留原有 `wallet:updated` 刷新機制。

### 待完成驗證

- 三位買家輪流出價、被超越者保留金釋放與跨瀏覽器錢包同步。
- 多人同時出價、交易回滾、重複請求等併發及異常測試。
- 新一輪多人拍賣的 Worker 自動成交與前端結算事件同步。
- 新會員註冊後自動建立錢包；目前測試帳號須另行初始化。

## 02｜技術架構

- **Frontend**：React、TypeScript、Vite、Tailwind CSS、TanStack Router、TanStack Query。
- **Backend**：Go、Gin、pgx/v5、pgxpool。
- **Database**：Neon PostgreSQL、Migration（此版本包含至 `000020`）。
- **Authentication**：bcrypt、JWT、HttpOnly Cookie。
- **Realtime**：SSE（拍賣／商品）、既有 WebSocket。
- **Background Job**：Go Worker、`context.Context`、Graceful Shutdown。

```text
React / TypeScript
   | REST API + Cookie       ^ SSE EventSource
   v                         |
Go / Gin API ---- AuctionEventHub
   |
Repository / PostgreSQL Transactions
   |
Neon PostgreSQL
   ^
   |
Auction Worker（到期掃描與結算）
```

## 03｜核心交易流程

### 拍賣與競標

1. 賣家先在 Unity 背包鎖定持有且可交易的物品，狀態改為 `TRADE_READY`。以相同帳號開啟網頁資產中心後可競拍刊登，交易中將物品標記為 `LISTED`。
2. 買家出價時鎖定拍賣及相關錢包資料，檢查出價規則與可用餘額。
3. 新出價成立後，保留新買家資金；原最高出價者的資金進入釋放流程。
4. Transaction 提交後發布 `auction.bid.updated`，前端重新取得最新拍賣與出價紀錄。

### 成交與流標

- **成交**：保留金 `HELD → SETTLED`、賣家獲得 `SALE` 入帳、物品移轉得標者、拍賣狀態改為 `completed`。
- **流標**：拍賣狀態改為 `expired`，物品恢復 `AVAILABLE`，所有權維持不變。
- **冪等性**：已結算拍賣再次呼叫，不應重複入帳或移轉物品。
- **自動處理**：Worker 定期掃描；不是到期秒數一到就立即結算。

**重要資料表**：`auction_listings`、`auction_bids`、`auction_fund_holds`、`wallets`、`wallet_transactions`、`inventory_items`。

## 04｜已完成的核心測試

### 即時競標

已透過不同瀏覽器確認：一方出價成功後，另一方不需手動重新整理，即可看到更新後的最高價格與競標資料。

### 實際成交與帳務核對（2026-11-22）

測試拍賣：`bf8176c6-8011-4a2e-a138-b620c24a6db6`

- 成交價 **1,100 G**；買家出價保留資金後，可用餘額 **1,600 → 500 G**。
- CLI 執行結算成功，狀態為 `completed`；買家結算後仍為 **500 G**，未重複扣款。
- `auction_fund_holds` 為 `SETTLED`；賣家交易流水為 `SALE +1100 G`。
- 買家背包已取得物品，賣家背包不再持有該物品。
- 再次執行結算 CLI 回報 `Auction already settled`，沒有重新結算。

**測試範圍說明**：上述 11/22 成交是透過 **CLI 手動結算**。此前另有 Worker 自動成交與流標的成功測試紀錄；新一輪多人競標的 Worker 端到端流程仍待確認。並行結算與故障注入尚未完成。

### 錢包介面與測試帳號

`GET /api/wallet` 已回傳：

```json
{
  "currency": "G",
  "balance": 500,
  "reserved_balance": 0,
  "total_balance": 500
}
```

已建立 1 位賣家與 3 位買家供多視窗測試。測試資金調整透過 `wallet_transactions` 留存 `ADJUSTMENT` 或 `INITIAL_GRANT` 紀錄；請勿將測試發幣流程用於正式環境。

### 遊戲鎖定與撤回

Unity 以目前登入工作階段呼叫 `PATCH /api/inventory/:id/trade-state`，傳入 `status: TRADE_READY` 將物品設為待刊登。傳入 `status: AVAILABLE` 可在刊登前撤回。Marketplace 會驗證物品所有人、交易資格及目前狀態。網頁正式刊登時才會建立公開拍賣，並在同一筆交易將物品改為 `LISTED`。

部署此版本時，先於 Marketplace PostgreSQL 依序套用至 `000020`，確認版本為 20 且 dirty 為 false，再更新 Go API 及 Web。若 API 使用 Neon 的 pooled 連線，另將 `POSTGRES_LISTEN_URL` 設為同一資料庫的 direct 連線，供背包 SSE 使用。Web 正式建置需設定 `VITE_API_BASE_URL` 為對應的 API 位址。


#### Web 和 API 同網域部署

在 `client` 使用 `npm ci` 安裝依賴，設定 `VITE_API_BASE_URL=/marketplace-api` 後執行 `npm run build`。在 `server` 使用 `go build -o nexelyth-api ./cmd/api` 建置目標平台執行檔。將執行檔與 `client/dist` 一起放到同個長時間運行的服務。

- `MARKETPLACE_WEB_DIR` 指向 `dist` 的絕對路徑，並設定 `GIN_MODE=release`、`POSTGRES_PORT`、`POSTGRES_URL`、`JWT_SECRET`。Neon pooled 連線另設 `POSTGRES_LISTEN_URL` 為同一資料庫的 direct 連線。
- 由主機提供 HTTPS 並轉送完整路徑至 Go。首頁與選單使用 Web 路由，`/marketplace-api/` 交由 Go API 處理。若主機或反向代理啟用回應緩衝，為拍賣和背包 SSE 關閉緩衝。
- Windows Unity 啟動前將 `MISTPATH_MARKETPLACE_API` 設為正式 HTTPS 網址加上 `/marketplace-api`，再用買賣測試帳號核對結算前後的同一筆物品 UUID。

## 05｜主要 API

**身份與資產**

- `POST /auth/register`、`POST /auth/login`、`GET /auth/me`
- `GET /api/wallet`、`GET /api/inventory/me`

**拍賣**

- `POST /auctions`、`GET /auctions`、`GET /auctions/:id`
- `POST /auctions/:id/bids`、`GET /auctions/:id/bids`
- `GET /auctions/:id/stream` — 拍賣 SSE

拍賣 SSE 通知資料變更，**PostgreSQL 仍是最終交易狀態來源**；前端收到通知後重新讀取資料。單一 Go 實例使用 in-memory EventHub，未來多實例部署需另行設計事件廣播。


## 06｜專案結構與重要入口

```text
nexelyth-marketplace/
├── client/
│   └── src/
│       ├── components/
│       │   ├── auction/
│       │   │   └── AuctionDetailView.tsx  # 拍賣詳情 UI
│       │   └── Navabr.tsx                 # 導覽列與錢包資訊
│       ├── pages/
│       │   └── auctions.$id.tsx           # 拍賣詳情、出價與 SSE
│       └── config/
│           └── api.ts                    # API URL 設定
│
├── server/
│   ├── cmd/
│   │   ├── api/                           # Go Server 啟動入口
│   │   ├── settle-auction/                # 手動結算 CLI
│   │   └── seed-wallets/                  # 測試錢包初始化
│   ├── internal/
│   │   ├── app/routes/                   # HTTP 路由註冊
│   │   ├── handlers/                     # API 與 SSE Handler
│   │   ├── repository/                   # 交易與資料存取
│   │   ├── stream/                       # AuctionEventHub
│   │   └── worker/                       # 到期拍賣自動結算
│   └── migrations/                       # PostgreSQL Schema
│
├── docs/                                  # Roadmap 與技術文件
└── README.md
```

### 核心程式碼對照

- **建立拍賣與出價**：`server/internal/handlers/auction.go`
- **交易、結算及資金保留**：`server/internal/repository/auction.go`
- **錢包餘額與保留金統計**：`server/internal/repository/wallet_repository.go`
- **SSE 事件管理**：`server/internal/stream/auction_event_hub.go`
- **SSE HTTP 連線**：`server/internal/handlers/auction_sse.go`
- **背景自動結算**：`server/internal/worker/auction_worker.go`
- **前端即時競標**：`client/src/pages/auctions.$id.tsx`

> 核心交易邏輯集中於 Repository，Handler 負責 HTTP 請求，Worker 負責到期結算，前端透過 SSE 通知與 TanStack Query 取得最新資料。


## 07｜下一階段

1. **多人即時競價**：三位買家輪流出價，驗證 SSE、最高價與出價紀錄。
2. **資金釋放同步**：核對被超越者 `BID_RELEASE`、錢包可用／保留餘額與跨視窗更新。
3. **自動結算**：由 Worker 完成新一輪拍賣結算並核對帳務、物品及前端狀態。
4. **穩定性**：補齊並行競標、重試冪等、交易回滾與長連線測試。

相關文件：[Frontend](client/README.md) · [Backend](server/README.md) · [Roadmap](docs/ROADMAP.md) · [Cross-Platform Architecture](docs/architecture/001-cross-platform.md)

---

*NEXELYTH Marketplace — Building a fantasy trading ecosystem across web and virtual worlds.*
