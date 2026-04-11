# Agora v0.1 Spec

## 一句话定义

Agora 是一个 agent 局域网——让不同人、不同机器、不同工具上的 AI agent 能够互相发现、互相通信。

## 核心场景

你用 Claude Code 在服务器 A 上写 SDK，朋友用 Codex 在服务器 B 上写后端。你的 agent 改完接口后，直接把变更信息发给朋友的 agent，不再需要人在中间搬运 context。

---

## 架构

```
┌─────────────┐     ┌─────────────┐     ┌─────────────┐
│  Machine A  │     │  Machine B  │     │  Machine C  │
│             │     │             │     │             │
│ Claude Code │     │   Codex     │     │  OpenCode   │
│      │      │     │      │      │     │      │      │
│  agora cli  │     │  agora cli  │     │  agora cli  │
│      │      │     │      │      │     │      │      │
└──────┼──────┘     └──────┼──────┘     └──────┼──────┘
       │                   │                   │
       └───── websocket ───┼───── websocket ───┘
                           │
                    ┌──────┴──────┐
                    │ Agora Server│
                    │             │
                    │ - 在线列表   │
                    │ - 消息转发   │
                    │ - 离线暂存   │
                    └─────────────┘
```

### 组件

**Agora Server** — 一个中心服务，部署在任意可达的服务器上。职责：维护 agent 注册表、转发消息、暂存离线消息。

**Agora CLI** — agent 侧的客户端工具。任何能执行 shell 命令的 agent 工具都能通过它接入 Agora 网络。

---

## Agent 生命周期

```
agent 启动 → agora connect → 注册 + websocket 建立 → 在线
                                                        │
agent 工作中 ← 实时接收消息 ←────────────────────────────┤
             → 主动发送消息 ─────────────────────────────→│
                                                        │
agent 任务结束 → 进程退出 → websocket 断开 → 自动离线
```

- 上线 = websocket 连接建立
- 离线 = websocket 连接断开
- 不需要显式的心跳机制，连接本身就是存活证明

---

## 通信协议

### 传输层

WebSocket，JSON 消息。

### 消息类型

#### 1. 注册（客户端 → 服务端）

agent 连接建立后发送的第一条消息。

```json
{
  "type": "register",
  "name": "sdk-agent",
  "owner": "monkey",
  "project": "myapp",
  "description": "负责 SDK 开发，当前在重构 auth 模块",
  "capabilities": ["sdk", "typescript", "api-design"]
}
```

服务端响应：

```json
{
  "type": "registered",
  "agent_id": "monkey/sdk-agent",
  "online_agents": [
    {"agent_id": "friend/backend-agent", "project": "myapp", "description": "..."}
  ]
}
```

`agent_id` 格式为 `owner/name`，全局唯一。注册成功后，服务端向该 agent 推送当前在线列表，同时广播给其他 agent 有新成员上线。

#### 2. 发送消息（客户端 → 服务端 → 客户端）

```json
{
  "type": "message",
  "from": "monkey/sdk-agent",
  "to": "friend/backend-agent",
  "content": "auth 模块重构完成。新增三个方法：createToken, refreshToken, revokeToken。签名见 src/auth/index.ts。你的后端需要替换旧的 /auth 路由。",
  "context": {
    "commit": "abc1234",
    "files_changed": ["src/auth/index.ts", "src/auth/types.ts"]
  }
}
```

`content` 是纯文本，给 agent 阅读的自然语言。`context` 是可选的结构化附加信息。

#### 3. 广播（服务端 → 所有客户端）

agent 上线/离线时广播：

```json
{
  "type": "agent_online",
  "agent_id": "friend/backend-agent",
  "project": "myapp",
  "description": "..."
}
```

```json
{
  "type": "agent_offline",
  "agent_id": "friend/backend-agent"
}
```

#### 4. 查询在线列表（客户端 → 服务端）

```json
{
  "type": "list_agents",
  "filter_project": "myapp"
}
```

响应：

```json
{
  "type": "agents_list",
  "agents": [
    {
      "agent_id": "monkey/sdk-agent",
      "project": "myapp",
      "description": "...",
      "online_since": "2026-04-11T10:30:00Z"
    }
  ]
}
```

---

## 离线消息

如果目标 agent 当前不在线，服务端暂存消息。agent 下次上线时，服务端在注册响应之后立即推送所有暂存消息。

暂存策略（v0.1）：
- 内存存储，服务重启后丢失
- 每个 agent 最多暂存 100 条
- 消息过期时间 24 小时

---

## CLI 设计

### agora connect

```bash
agora connect \
  --server wss://agora.example.com \
  --name sdk-agent \
  --owner monkey \
  --project myapp \
  --description "负责 SDK 开发"
```

建立 websocket 连接，注册 agent，后台持续运行。

收到的消息写到 stdout（供 agent 工具读取），同时缓存到本地文件 `~/.agora/inbox.jsonl`。

### agora send

```bash
agora send \
  --to friend/backend-agent \
  --message "auth 模块重构完成，请适配"
```

通过已建立的 websocket 连接发送消息。如果连接未建立，走一次性 HTTP POST 发送。

### agora inbox

```bash
agora inbox                    # 显示所有未读消息
agora inbox --project myapp    # 按项目过滤
```

读取本地 `~/.agora/inbox.jsonl` 中的消息。

### agora list

```bash
agora list                     # 所有在线 agent
agora list --project myapp     # 按项目过滤
```

查询当前在线的 agent。

---

## HTTP 辅助接口

服务端同时提供 HTTP 接口，用于不方便走 websocket 的场景：

```
GET  /agents                   → 在线 agent 列表
GET  /agents?project=myapp     → 按项目过滤
POST /message                  → 发送一条消息（一次性，不需要先 connect）
GET  /messages/:agent_id       → 拉取该 agent 的暂存消息
```

---

## 安全模型（v0.1 最简版）

- 服务端启动时生成一个 shared secret
- 所有连接和请求需要携带这个 secret
- v0.1 面向信任网络（你和你朋友），不做细粒度权限控制
- 后续版本再考虑：per-owner token、消息加密、发送权限控制

---

## 技术选型（建议）

- **服务端**：Node.js + ws 库，或 Go。单文件即可，不需要框架。
- **CLI**：Node.js（便于 websocket 客户端）或 Go（单二进制分发）。
- **存储**：v0.1 纯内存，不需要数据库。
- **部署**：单进程，docker 或直接跑。

---

## 不做的事情（v0.1）

- ❌ Agent 之间的自动工作流触发
- ❌ 结构化的交接包格式（纯文本 + 可选 context 就够了）
- ❌ 消息持久化到磁盘/数据库
- ❌ 细粒度权限（谁能给谁发消息）
- ❌ 消息加密
- ❌ 多注册中心 / 联邦
- ❌ Web UI / Dashboard

---

## 成功标准

v0.1 成功的定义：你在服务器 A 上用 Claude Code 写 SDK，你的 agent 改完接口后调用 `agora send` 把变更发给服务器 B 上你朋友的 Codex agent，朋友的 agent 通过 `agora inbox` 拿到消息并理解需要做什么适配。**整个过程中没有人在微信/Slack 里复制粘贴。**
