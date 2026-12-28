# verifier

独立行为验证：构建目标目录、起服务、只断言 HTTP 行为
（不看源码）。用户/幂等键/商品名带随机后缀，硬编码答案无法通过。

```sh
python3 verifier/verify.py solution   # 期望 34/34，退出码 0
python3 verifier/verify.py initial    # 期望回归项通过、v2 项失败，退出码 1
```

依赖：Go 工具链（PATH 中，或 `~/workspace/tools/go/bin/go`）、
Python 3 标准库。覆盖：已有功能回归、游标分页（不重不漏/空页/
非法游标与 limit/钳制/过滤）、跨端字段裁剪（desktop/mobile/
legacy、请求头与查询参数优先级）、幂等下单（重放/冲突/缺 key/
校验失败不烧 key/按用户作用域/旧字段别名归一化）、
20 路并发同 key 只生成一单、50 路并发不同 key 全部成功。
