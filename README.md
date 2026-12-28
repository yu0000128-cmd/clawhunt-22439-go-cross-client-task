# Go 微服务 · 跨端适配（中等）

## 背景

已有订单微服务（`initial/`，Go 标准库、零第三方依赖、内存存储）
只提供旧接口：

| 接口 | 说明 |
| --- | --- |
| `GET /healthz` | 健康检查 |
| `GET /api/orders/{id}` | 按 id 查订单（全字段） |
| `POST /api/orders` | 旧版下单（非幂等） |
| `GET /api/orders` | 旧版列表（全量、无分页） |

种子数据 5 条（`ord-0001`…`ord-0005`）。现在移动端与桌面端要共用
同一套新接口，旧客户端还要继续能用。请在不破坏已有功能的前提下
补齐 v2 接口。`initial/v2.go` 是待实现骨架（返回 501）。

## 目标

### 1. `GET /api/v2/orders` — 游标分页 + 跨端字段裁剪

查询参数：

- `cursor`：不透明游标（上一页返回的 `next_cursor`）；缺省从头。
  非法游标返回 400，错误码 `invalid_cursor`。
- `limit`：默认 20；非正整数返回 400（`invalid_limit`）；
  大于 100 时钳制为 100。
- `client`：`desktop`（默认，全字段）/ `mobile`（精简字段：
  `id,item,quantity,total_cents,status`）/ `legacy`（旧字段名：
  `order_id,userId,sku,qty,amount_cents,state`）。也可经
  `X-Client` 请求头指定，查询参数优先。未知取值返回 400
  （`unknown_client`）。
- `user_id`、`status`：可选过滤。

响应：`{"items":[...],"next_cursor":"...","has_more":bool}`。
按插入顺序稳定分页，不重不漏；`has_more=false` 时
`next_cursor=""`；空页 `items` 必须是 `[]` 而非 `null`。

### 2. `POST /api/v2/orders` — 幂等下单

- 必须带 `Idempotency-Key` 请求头（≤128 字符），缺失返回 400
  （`idempotency_key_required`）。
- 请求体当前字段：`user_id,item,quantity,total_cents,note`；
  同时接受旧客户端别名字段 `userId,sku,qty,amount_cents`
  （归一化后判重）。
- 校验：`user_id`、`item` 非空，`quantity>0`，`total_cents>=0`；
  失败返回 400，且**不消耗幂等键**（改对后可用同一 key 重试）。
- 同一 `user_id` 下同 key + 同归一化请求体：重放原订单，
  200 + 响应头 `Idempotency-Replayed: true`，不新建。
- 同 key + 不同请求体：409（`idempotency_conflict`）。
- key 按 `user_id` 作用域：不同用户同 key 互不影响。
- 并发重复提交（同 key 同体）只能生成一单，其余全部重放同一 id。
- 响应字段同样按 `client` 裁剪；首次创建 201。

### 约束

- 已有接口行为不得改变（回归面，verifier 会查）。
- 仅依赖 Go 工具链与标准库，不引入第三方依赖、不联网、
  不使用真实数据/凭证。
- 错误统一信封：`{"error":{"code":"...","message":"..."}}`。
- 服务监听 `127.0.0.1:$PORT`（默认 8080）。

## 交付格式

- `initial/`：初始 workspace（已有功能可跑、v2 待实现）。
- `solution/`：参考解完整实现。
- `verifier/verify.py`：独立行为验证脚本，
  `python3 verifier/verify.py <initial|solution>`；
  对未实现版本应失败、对正确实现应全过。
- `LICENSE`、`来源与授权说明.md`、`验证记录.md`。

## 验收标准

1. 任务说明、初始 workspace、参考解、verifier 齐全。
2. 环境仅依赖 Go 工具链即可独立启动、稳定复现。
3. verifier 独立复核，覆盖功能与回归、正确性，含并发一致性。
4. 不完整实现/规避测试不通过（随机后缀防硬编码）；
   不同正确实现均通过（只断言 HTTP 行为，含空页、重复幂等键、
   并发重复提交、旧客户端字段兼容等边界）。
5. 附来源与授权说明；零第三方依赖。
