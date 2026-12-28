# initial workspace

已有订单微服务（Go 标准库，零第三方依赖）。已有功能可直接运行，
v2 跨端接口为待实现骨架（返回 501）。

```sh
go run .            # 默认监听 127.0.0.1:8080，可用 PORT 覆盖
curl localhost:8080/healthz
curl localhost:8080/api/orders
```

任务说明见上级目录 `README.md`。
