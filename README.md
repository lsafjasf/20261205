# 20261205

## AI 实验分流服务

基于 **Go 1.24 标准库**实现的实验分流（feature flagging / A-B test）服务，
无任何第三方依赖。核心承诺：

- **稳定哈希分流**：使用标准库 `hash/fnv`（FNV-1a-64）对
  `实验盐值:用户稳定身份键` 做确定性哈希并取模 100 分桶。
  选用 `hash/fnv` 而非 `hash/maphash` 的原因：`maphash` 的 Seed
  随机且不可序列化，跨进程/重启后结果不稳定，无法满足分桶一致性；
  FNV 对固定输入输出恒定，可离线复算审计。
- **记录分流依据**：每条归属持久化算法、盐值、哈希输入、身份键、
  桶号与分组，任何人都可按依据复算出相同结果。
- **属性变化不换组**：用户属性只写入快照，不参与哈希。属性变更后
  重新评估，桶号与分组保持不变。
- **冲突实验优先级（本地 mock）**：同一冲突域内每用户最多一个活跃归属，
  裁决规则为 mock 覆盖 > `Priority` 降序 > 实验 ID 字典序兜底，
  裁决留痕并在实验页/接口返回冲突提示。
- **停止后保留历史**：实验停止后状态落盘，既有归属标记
  `retained`（不活跃但保留桶号与结果），新用户不再进入该实验。
- **JSON 文件持久化**：实验定义、用户属性快照、分流归属分三个 JSON
  文件存储，写入采用临时文件 + 原子 rename。

## 目录结构

```
main.go                       入口：mock 实验种子 + HTTP 服务
internal/experiment/types.go  领域模型
internal/hash/stable.go       稳定哈希分桶与分组映射
internal/priority/resolver.go 本地 mock 冲突优先级裁决
internal/store/               JSON 文件持久化（原子写）
internal/service/service.go   分流编排（粘性、冲突、停止保留）
internal/httpapi/             HTTP 接口与实验页（html/template 渲染）
```

## 运行

```bash
go run .                      # 默认 :8080，数据目录 ./data
ADDR=:9090 DATA_DIR=/tmp/x go run .
```

## 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/experiments` | 实验页（接口渲染 HTML，含冲突提示） |
| GET | `/api/experiments` | 实验清单 + 当前冲突 |
| GET | `/api/conflicts` | 冲突裁决结果 |
| POST | `/api/evaluate` | 分流评估，body：`{"user_id":"u1","attrs":{...}}` |
| GET | `/api/users/{userID}` | 用户属性快照 + 全量历史归属 |
| POST | `/api/experiments/{experimentID}/stop` | 停止实验并保留历史 |

示例：

```bash
curl -X POST localhost:8080/api/evaluate \
  -H 'Content-Type: application/json' \
  -d '{"user_id":"user-100","attrs":{"city":"Shanghai"}}'
```

## 测试

```bash
go test ./...
```

测试覆盖：哈希确定性与分布、属性变化不换组、冲突优先级与 mock 覆盖、
裁决迁移留痕、停止后历史保留、新用户不进停止实验、JSON 重新加载持久化、
HTTP 接口与实验页冲突提示。
