# solution（参考解）

在 `initial/` 基础上完整实现 v2 跨端接口：游标分页、按客户端
字段裁剪（desktop 全字段 / mobile 精简 / legacy 旧字段名）、
幂等下单（按 user_id 作用域、校验失败不消耗 key、并发去重）。
已有接口行为保持不变。零第三方依赖，仅 Go 标准库。

```sh
go run .            # 默认监听 127.0.0.1:8080，可用 PORT 覆盖
```

验证：`python3 ../verifier/verify.py .`
