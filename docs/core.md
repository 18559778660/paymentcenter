# A / 支付中心 / B（壳包）

三方：

| 谁 | 是什么 |
|---|---|
| A 站 | 商户店（Shopyy / WooCommerce），顾客在这里点支付 |
| 支付中心 | 本系统（`paymyhub.com`），抽通道账号、记订单、拦规则 |
| B 站 | 另一台网站。**壳包是装在 B 上的 PHP**，不是第四套系统。壳包拿 Stripe 密钥去建 Checkout，并收 Stripe 回调 |

当前只走路 2：

```
顾客 → A 站 → 支付中心 /api/gateway/pay
              → B 壳包 /{运行目录}/check.php
              → Stripe 收银台
Stripe → B 伪装路径（如 /hook）→ 壳包 notify
      → 支付中心 /api/gateway/orderStatusUpdate
      → A 站异步通知
```

---

## 付款时谁调谁

**A 站 → 支付中心（不用登录）**

- `GET /api/gateway?channel=通道名或CODE` 或 `?group=分组名`  
  探活，能通就行。
- `POST /api/gateway/pay?channel=` 或 `?group=`  
  Header：`Api-Token`（商户密钥）。Body：A 的订单。  
  支付中心抽一个启用中的通道账号，转到对应 B 的壳包。成功回给 A 一个跳转地址（壳包的 `pay_skip_url`）。

**支付中心 → B 壳包（内部 hop，不是给 A 调的）**

- `POST https://{B域名}/{运行目录}/check.php`  
  带订单、Stripe 私钥、webhook 密钥。壳包建 Stripe Session，返回跳转 URL。

**B 壳包 → 支付中心**

- `POST /api/gateway/orderStatusUpdate`  
  壳包 `return.php` / `notify.php` / `cancel.php` 回写状态。  
  常用：`1` 成功，`2` 失败，`3` 取消，`6` 支付中。  
  成功/失败时支付中心再通知 A。

**Stripe → B（不是打到支付中心）**

- Stripe webhook 打到 B 的伪装路径（更新代码时登记的，例如 `/hook`）。  
  Nginx 转到壳包 `stripe_webhook.php` → `notify.php` → 上面的 `orderStatusUpdate`。

后台那一大串 `/api/channels`、`/api/orders` 是给管理端用的，A/B 付款不用。

---

## 「更新代码」做了什么

后台 **B站管理** 勾选记录，点「更新代码」。接口：

`POST /api/site-bs/update-code`  
Body：`{ "ids": [B站ID] }`

对每一个勾选的 B，只做两件事：

**1. 部署配置**

支付中心组一份 `config.php`（运行目录、伪装的 webhook/回调路径，路径从单词库抽），POST 到 B：

- 先试 `https://B/top.php?mode=1`
- 没有再试 `https://B/win.php?mode=1`

壳包收到后：把配置写入 `stripe_deal/config.php`，再把目录 `stripe_deal` **改名为后台填的运行目录**（例如 `online_payment`、`subscription`）。  

- 返回 `code=1`：部署成功，再用本次 config 的 `webhook_url` 登记 Stripe webhook。  
- 返回「运行目录有误」（`stripe_deal` 已不在）：**不再写新配置**，改调 `mode=2` 读现有 `config.php` 里的 `webhook_url` 补登，避免抽新路径建多条 webhook。  
- 其它失败：停止，不登记、不改「已更新」。  
两步都成功才打已更新标记。

写入 B 站 `config.php` 的字段：

| 字段 | 从哪来 | 干什么 |
|---|---|---|
| `dir` | 后台 B 站「运行目录」 | 壳包真实目录名 |
| `channel` | 平台，固定 `stripe` | 走哪套 PHP |
| `webhook_url` | 单词库「webhook链接」，没有就 `/webhook_page` | Stripe 回调伪装路径，伪静态转到 `stripe_webhook.php` |
| `form_url` `jump_url` `return_url` `cancel_url` `notify_url` | 单词库「回调路径」，没有就 `/form_page` 等 | 跳转/回跳/取消/异步伪装路径，伪静态转到 `index.php` |
| `refund_url` | 单词库「退款路径」，没有就 `/refund_page` | 退款伪装路径，伪静态转到 `stripe_refund.php` |
| `invoice` `page` `order_no` `order_id` | 写死 | 壳包内部参数名 |
| `invoice_prefix` `invoice_length` `invoice_tag` `type` | 写死 | 账单号格式 |
| `meta_data` | 空 | 占位 |

另外会改支付中心通道账号上的 `web_secret`（Stripe 的 `whsec_...`），这不是 `config.php` 字段。

**2. 创建 Stripe webhook**

对这个 B 上**已启用且填了私钥**的通道账号，POST：

`https://B/{运行目录}/stripe/webhook.php`

参数：`sk_secret`（账号私钥）、`callback_url`（B 域名 + 单词库抽的 webhook 路径）。

壳包拿私钥调 Stripe：这个回调地址还没有就创建，并把 `whsec_...` 写回支付中心该通道账号。Stripe 上已经有相同 URL 则不再建，也不覆盖密钥。

所以「更新代码」**不是改 PHP 源码**，是：写壳包配置 + 在 Stripe 登记回调。

**不点更新代码也可以付款。** 支付中心 hop 只认 B 域名 + 运行目录 + `check.php`，以及账号上的私钥、`whsec`。  
真正要一一对应的是这三套路径，必须相同：

1. B 的 `config.php` 里那 6 条伪装路径  
2. Nginx/Apache **伪静态**（壳包 `common/log/1.php` 会按 config 打出规则）  
3. Stripe 后台登记的 webhook URL = `https://B域名` + `webhook_url`

已经对上了就别再点。一点「更新代码」会从单词库抽**新路径**写进 config，伪静态和 Stripe webhook 不跟着改就会断。

---

## 注意

- 线上已经在跑、运行目录早就改过名的站（例如 somayae 的 `subscription`、`/hook`），**不要再点更新代码**，改名/重复建 webhook 会出事。
- 新 B、目录还是 `stripe_deal` 时才需要点一次。
- 支付中心 `POST /api/webhooks/stripe` 是旧路 1 遗留，现在付款不用。
- 壳包 `GET /api/gateway/getInfo` 支付中心没接这条；下单时订单已经随 `check.php` 带过去了。

---

## 退款（壳包）

管理端订单列表「退款」→ `POST /api/orders/{pc_id}/refund`：

1. 读 B 站 `config.refund_url`（没有则 `/refund_page`）  
2. POST JSON：`invoice`（pc_）、`transaction_number`（`pi_`）、`pay_amount`  
3. B 回 `code=2` 受理；订单标 `refunding`，若回包已 `succeeded` 则直接 `refunded`  
4. Stripe `charge.refunded` → B → `orderStatusUpdate` `status=4` → 标 `refunded`（暂不通知 A）

仅壳包；saas 暂未对接。B 站伪静态需能把 `refund_url` 转到 `stripe_refund.php`。
