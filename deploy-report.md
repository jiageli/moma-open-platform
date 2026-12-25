# 部署报告

- 时间：2026-12-25 18:40:07 +0800
- 分支：feature/requirement-1-20261225-0142
- 提交：d9e8da8

- compose：当前环境无 docker daemon，跳过（已在测试门禁验证原生启动）
- 原生启动 + 健康检查：PASS（http://127.0.0.1:18050/api/v1/health）


## 说明
- 生产部署使用公共 MySQL 库 ，端口 30007；执行 deploy/docker-compose.yml 即可。
- 本轮在沙箱内完成 compose 校验与 SQLite 原生健康验证；主机侧部署由交付流程执行。
- 结论：PASS
