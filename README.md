# 插件化执行系统（Go）

本项目是一个面向工程场景的插件化执行系统。主程序负责调度与治理，插件负责业务处理，二者通过统一 JSON 协议通信，实现低耦合、可扩展、可演进。

## 1. 项目概览

### 1.1 已实现能力

- 插件目录扫描与动态加载
- 插件启用 / 禁用管理（持久化）
- 串行与并行两种执行模式
- 插件异常隔离（子进程执行）
- 超时、重试、熔断保护
- 插件依赖关系与版本约束校验
- 热加载监听（目录变更自动重载）

### 1.2 适用场景

- 业务能力需要按需扩展
- 不希望频繁修改主程序
- 需要对插件故障进行隔离
- 需要支持多插件协同编排

## 2. 目录结构

```text
.
├── cmd/
│   └── plugin-host/
│       └── main.go
├── internal/
│   ├── executor/
│   │   └── process.go
│   ├── loader/
│   │   ├── loader.go
│   │   └── loader_test.go
│   ├── manager/
│   │   ├── manager.go
│   │   └── manager_test.go
│   ├── state/
│   │   ├── store.go
│   │   └── store_test.go
│   └── version/
│       ├── semver.go
│       └── semver_test.go
├── plugins/
│   ├── uppercase/
│   │   ├── main.go
│   │   └── plugin.json
│   ├── enrich/
│   │   ├── main.go
│   │   └── plugin.json
│   └── companion_affect/
│       ├── main.go
│       └── plugin.json
└── README.md
```

## 3. 主程序模块说明

### 3.1 `cmd/plugin-host/main.go`

- 命令入口与参数解析
- 支持命令：
  - `list`
  - `enable <plugin_id>`
  - `disable <plugin_id>`
  - `run`
  - `watch`

### 3.2 `internal/loader`

- 扫描 `plugins/` 下的 `plugin.json`
- 校验清单格式
- 生成目录快照用于热加载变更检测

### 3.3 `internal/executor`

- 通过子进程启动插件
- 负责 stdin/stdout JSON 协议通信
- 识别运行错误与超时错误

### 3.4 `internal/manager`

- 编排执行流程（串行 / 并行）
- 依赖关系检查与拓扑排序
- 版本约束校验
- 重试、熔断策略控制
- 汇总执行报告

### 3.5 `internal/state`

- 持久化插件启用 / 禁用状态
- 持久化熔断状态（连续失败次数、冷却截止时间、最近错误）

### 3.6 `internal/version`

- 语义化版本解析
- 版本比较与约束匹配（如 `>=1.0.0,<2.0.0`）

## 4. 插件协议与清单规范

### 4.1 通信协议

输入（Host -> Plugin）：

```json
{
  "data": {
    "text": "hello"
  }
}
```

输出（Plugin -> Host）：

成功：

```json
{
  "data": {
    "text": "HELLO"
  }
}
```

失败：

```json
{
  "error": "something failed"
}
```

### 4.2 `plugin.json` 字段

- `id`：插件唯一标识
- `name`：插件名称
- `version`：插件版本
- `description`：插件描述
- `command`：插件启动命令
- `timeout_ms`：超时（毫秒）
- `max_retries`：重试次数
- `failure_threshold`：熔断阈值（连续失败次数）
- `cooldown_ms`：熔断冷却时长（毫秒）
- `min_host_version`：主程序最低版本要求
- `dependencies`：依赖插件及其版本约束

## 5. 每个插件的详细说明

### 5.1 `uppercase` 插件

文件：

- `plugins/uppercase/plugin.json`
- `plugins/uppercase/main.go`

功能：

- 从 `data.text` 读取文本
- 去除首尾空白
- 转换为全大写
- 将结果写回 `data.text`

输入示例：

```json
{"data":{"text":" hello plugin system "}}
```

输出示例：

```json
{"data":{"text":"HELLO PLUGIN SYSTEM"}}
```

使用价值：

- 作为文本标准化处理步骤
- 可放在流水线前段，给后续插件提供稳定输入

### 5.2 `enrich` 插件

文件：

- `plugins/enrich/plugin.json`
- `plugins/enrich/main.go`

功能：

- 在输入数据中追加元信息：
  - `processed_at`：处理时间
  - `handled_by`：插件标识

依赖关系：

- 依赖 `uppercase`
- 版本约束：`>=1.0.0,<2.0.0`

输入示例：

```json
{"data":{"text":"HELLO PLUGIN SYSTEM"}}
```

输出示例：

```json
{
  "data":{
    "text":"HELLO PLUGIN SYSTEM",
    "processed_at":"2026-04-21T10:00:00+08:00",
    "handled_by":"enrich@1.0.0"
  }
}
```

使用价值：

- 为后续链路提供可审计元数据
- 便于日志追踪与处理链回放

### 5.3 `companion_affect` 插件

文件：

- `plugins/companion_affect/plugin.json`
- `plugins/companion_affect/main.go`

功能：

- 识别输入文本中的情绪倾向
- 输出可用于数字人交互编排的结构化提示：
  - `emotion_label`
  - `emotion_score`
  - `gesture_hint`
  - `facial_hint`
  - `tone_hint`
  - `reply_style_hint`
- 同时补充运行元信息 `companion_runtime`

输入示例：

```json
{"data":{"text":"我今天真的好累，有点难过"}}
```

输出示例（核心字段）：

```json
{
  "data":{
    "text":"我今天真的好累，有点难过",
    "affect":{
      "emotion_label":"sad_or_stressed",
      "emotion_score":80,
      "gesture_hint":"慢速点头，身体前倾",
      "facial_hint":"眉头轻皱，眼神专注",
      "tone_hint":"低语速、低音量、安抚感",
      "reply_style_hint":"先共情，再给陪伴式引导，避免说教"
    }
  }
}
```

使用价值（与你投递岗位强相关）：

- 对话层：为个性化对话模型提供“回复风格”提示
- 动作层：为 3D 动作生成提供“手势/姿态”提示
- 表情层：为面部驱动提供“表情强度”提示
- 语音层：为 TTS 提供“语速/语调”提示

## 6. 运行与使用

### 6.1 查看插件

```bash
go run ./cmd/plugin-host list
```

### 6.2 启停插件

```bash
go run ./cmd/plugin-host disable enrich
go run ./cmd/plugin-host enable enrich
```

### 6.3 执行（串行）

```bash
go run ./cmd/plugin-host run --data-file input.json --pretty
```

### 6.4 执行（并行）

```bash
go run ./cmd/plugin-host run --parallel --data-file input.json  --pretty
```

### 6.5 执行时设置治理参数

```bash
go run ./cmd/plugin-host run --data-file input.json --timeout-ms 3000 --retries 1 --failure-threshold 2 --cooldown-ms 5000
```

### 6.6 热加载监听

```bash
go run ./cmd/plugin-host watch --interval-ms 1500
```

## 7. 运行结果说明

`run` 命令返回结构化报告，主要字段：

- `started_at` / `ended_at`：执行时间边界
- `parallel`：是否并行
- `input`：原始输入
- `final`：最终输出
- `results`：每个插件执行结果
  - `status`：`ok / error / skipped`
  - `duration_ms`：耗时
  - `attempts`：尝试次数
  - `error`：错误信息
  - `output`：插件输出

## 8. 测试

```bash
go test ./...
```

当前测试覆盖：

- 状态持久化与熔断生命周期
- 依赖拓扑排序与环检测
- 版本约束匹配
- 热加载快照变化检测

## 9. 后续扩展建议

- 熔断半开（half-open）与探活
- 插件资源配额（CPU/内存）
- 可视化监控与链路追踪
- 支持 HTTP / gRPC / WASM 插件协议

