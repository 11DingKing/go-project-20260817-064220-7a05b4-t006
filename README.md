# golddca — 黄金定投 vs 一次性买入回测对比工具

`golddca` 是一个面向普通投资者的本地科学计算工具：给定一份本地保存的黄金日度收盘价
文件，对「定投（DCA）」与「一次性买入（Lump Sum）」两种策略做回测，输出指标对照表与
分年收益表，并支持多组定投频率/周期参数批量对比。工具不依赖任何在线数据源，也不提供
HTTP 服务，纯本地命令行执行。

## 功能特性

- 数据清洗：剔除价格非正、日期重复的记录，按日期升序对齐交易日。
- 两种策略：
  - **一次性买入**：起始日全仓成交，持有至期末。
  - **定投**：按固定频率等额买入，逐期累计克重与现金余额，期末结算。
- 核心指标：期末总市值、年化收益率、每克平均成本、最大回撤、年化波动率。
- 多组频率/周期批量对比（如 `week:1,month:1,month:3`）。
- 分年收益表（采用 Simple-Dietz 法，剔除当年新增投入的影响，避免定投首年失真）。
- **幂等**：同一输入多次运行得到完全一致的字节级结果。
- **失败恢复**：定投按每次买入落地检查点（checkpoint），运行中途失败可从已保存的
  中间结算文件续算，而非从头重跑；续算结果与一次性跑完完全一致。
- 边界处理：价格序列不足、起止日期越界、清洗后无有效记录时给出明确提示并退出。

## 项目结构

```
golddca/
├── go.mod                      # 模块定义，go 1.26，无 toolchain，无外部依赖
├── Dockerfile                  # 多阶段构建，支持 amd64/arm64
├── Makefile                    # build/test/verify 等便捷目标
├── README.md
├── cmd/golddca/main.go         # CLI 入口，装配数据流与检查点续算
├── examples/gold.csv           # 可复现示例数据（2018-2023，1565 个交易日）
└── internal/
    ├── config/    config.go    # 参数解析、校验、确定性 runID（含数据文件哈希）
    ├── dataparse/ parse.go     # CSV 解析与逐行校验
    ├── cleaning/  clean.go     # 去重/排序/正向价格/区间切片与越界检查
    ├── strategy/  strategy.go  # PriceSeries、调度、公共类型
    │              lump.go      # 一次性买入
    │              dca.go       # 定投（检查点续算 + context 取消）
    ├── metrics/   metrics.go   # 年化/最大回撤/波动率/分年收益
    ├── checkpoint/checkpoint.go# 原子化检查点读写（续算）
    └── report/    report.go    # 指标对照表/分年表/确定性 JSON·CSV 输出
```

生产包 7 个（`cmd/golddca` + 6 个 `internal/*`），生产 Go 文件 10 个，测试文件 7 个、
测试函数 41 个。

## 输入

- **数据文件**：两列 CSV，首行表头 `date,price`（也支持中文表头 `日期,收盘价`），
  日期格式 `YYYY-MM-DD`，价格为正浮点数。见 `examples/gold.csv`。
- **投资总金额** `-total`：货币单位金额，必须为正。
- **起止日期** `-start` / `-end`：`YYYY-MM-DD`，必须落在数据覆盖范围内。
- **手续费率** `-fee`：每次买入按毛额计费的比例，区间 `[0,1)`，如 `0.005` 表示 0.5%。
- **定投频率与周期** `-schedules`：逗号分隔的 `unit:every`，`unit ∈ {day,week,month}`，
  `every` 为正整数。例如 `month:3` 表示每 3 个月买入一次。
- **工作目录** `-workdir`：存放检查点与结果文件（默认 `./.work`）。
- **输出路径** `-out`：可选，JSON 结果文件路径（默认 `<workdir>/result.json`）。
- **续算开关** `-resume`（默认 `true`）：是否从已有检查点续算；`-resume=false` 关闭。

## 输出

- 标准输出打印「策略指标对照表」与「分年收益表」。
- `<workdir>/result.json`：机器可读的完整结果（指标 + 分年），字节级稳定。
- `<workdir>/result.csv`：指标对照表的 CSV 版本。
- 当 `-out` 指定时，额外把 JSON 写到该路径。

## 构建与运行

```bash
# 直接构建并运行
go build -o golddca ./cmd/golddca
./golddca \
  -data examples/gold.csv \
  -total 120000 \
  -start 2018-01-01 -end 2023-12-29 \
  -fee 0.005 \
  -schedules "week:1,month:1,month:3" \
  -workdir ./.work

# 或使用 Make
make run
```

### 输出示例（节选）

```
=== Strategy comparison ===
STRATEGY  SCHEDULE  END_VALUE  TOTAL_COST  TOTAL_FEE  SHARES(g)  AVG_COST/g  ANN_RETURN%  MAX_DD%  VOLATILITY%
lump      lump      359203.65  120000.00   600.00     432.6087   277.3869    20.07        5.99     7.30
dca       week:1    198069.01  120000.00   600.00     238.5454   503.0489    8.72         1.93     50.69
dca       month:1   199388.95  120000.00   600.00     240.1351   499.7188    8.84         3.80     48.99
dca       month:3   202544.46  120000.00   600.00     243.9354   491.9335    9.13         4.24     45.59
```

## 测试方法

```bash
go test -timeout=120s -count=1 ./...
```

测试覆盖：正常路径（解析/清洗/策略/指标/报告）、错误路径（非法价格/日期/越界/非法调度）、
状态迁移与失败恢复（检查点续算、context 取消后续算）、并发（检查点原子并发写），
不依赖任何运行中的外部服务。

## 幂等与失败恢复说明

- **幂等**：结果文件仅由输入与数据内容决定，不含时间戳；同一输入两次运行的
  `result.json` 哈希完全一致。
- **续算**：定投每完成一次买入即写入检查点 `<workdir>/<runID>_dca_<schedule>.json`
  （原子写：临时文件 + rename）。运行中途进程被中断或保存失败时，检查点保留在最近一次
  成功买入处；下次运行（`-resume` 默认开启）会加载检查点，从下一期继续。`runID` 由全部
  参数与数据文件内容的 SHA-256 派生，参数或数据不同则不会误续算。

## 边界条件

- 起始日早于数据首日、或结束日晚于数据末日：提示并退出（退出码 1）。
- 清洗后无有效记录：提示 `no valid records remain after cleaning` 并退出。
- 所选周期在区间内无法产生任何买入日：提示并退出。
- 数据文件为空或全部非法：解析/清洗阶段即报错退出。

## Docker

```bash
# 构建（支持 amd64 与 arm64）
docker build -t golddca:latest .

# 运行：把数据目录挂进容器，执行回测
docker run --rm -v "$PWD/examples:/data:ro" -v "$PWD/.work:/out" golddca:latest \
  -data /data/gold.csv \
  -total 120000 -start 2018-01-01 -end 2023-12-29 \
  -fee 0.005 -schedules "week:1,month:1" -workdir /out -out /out/result.json

# 多架构构建（需要 buildx）
docker buildx build --platform linux/amd64,linux/arm64 -t golddca:latest .
```

镜像为多阶段构建：`golang:1.26-bookworm` 编译静态二进制，`alpine:3.20` 仅承载可执行
文件并以非 root 用户运行。本工具为本地命令行工具，不暴露任何端口。
