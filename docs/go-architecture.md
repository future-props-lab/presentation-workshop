# Go 演示导入导出边界

演示保留独立应用和插件。公共壳及插件结构由关联实施维护；这里描述提供方 Go 后端，不改变用户首页、项目和编辑流程。

```mermaid
flowchart LR
    HTTP[HTTP 字段与文件流] --> UC[transfer 用例]
    UC --> Native[exchange 原生格式规则]
    UC --> Repo[Repository 小接口]
    UC --> Codec[Codec 小接口]
    Repo --> SQL[本应用 SQLite 与引用回执]
    Codec --> Engine[独立 OOXML/Pillow 引擎]
    UC --> Auth[Core 当前授权复核]
```

`internal/model` 持有无存储依赖的项目值。`internal/usecase/transfer` 决定格式、原生包构造、预检及授权复核，不接收 HTTP Request，也不打开数据库或启动进程。Repository 返回指定所有者和版本的快照，负责有界原件读取、业务与回执事务、持久恢复。Codec 只接收文稿和准入的文件，替换实现不需要改变业务流程。

HTTP 层负责 multipart、字段与响应投影；`cmd/fpl-presentation` 装配真实 Store 和专用引擎。普通 JSON/原生归档不需要 Python。导出在转换后复核授权再返回字节；导入在暂存后、存储发布前再次复核，沿用原请求编号、确认标记和恢复决议。授权调用受调用方取消及五秒上限约束。

这次抽取保留旧 Schema、数据库事务、CAS、回执指纹、素材引用和原生包格式；未把事务拆到多个适配器。模板流程及归档专属规则的后续分层另行推进，不能据此认为全部架构整改已完成。
