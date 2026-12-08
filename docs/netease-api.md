# 网易云音乐 API 部署教程

本指南说明如何部署 [NeteaseCloudMusicApiEnhanced/api-enhanced](https://github.com/neteasecloudmusicapienhanced/api-enhanced)，并将其接入 `hongtang-live` 的音乐页与「正在听」封面补全功能。

---

## 一、为什么需要自建 API？有没有更好的数据获取方法？

网易云音乐**没有**面向个人开发者的官方开放 API，也没有 OAuth 授权接口；其网页端和客户端均使用私有加密协议（`weapi` / `eapi`）。在当前架构下，不同数据获取方式的取舍如下：

| 方案 | 能拿到的数据 | 优点 | 缺点 / 局限 |
|---|---|---|---|
| **自建 `api-enhanced`（推荐）** | 个人歌单、红心喜欢、最近播放、周榜/总榜、歌曲封面与直达链接 | 社区持续跟进网易云风控与加密变更；同机 Docker 内网直连零公网延迟；`hongtang-live` 内置本地快照（`nesync`），访客不直接打上游 | 需多跑一个轻量 Node.js 容器（约 60–100 MB 内存）；扫码 Cookie 偶尔需重新绑定 |
| **仅用客户端上报（不部署 API）** | 电脑 SMTC/MPRIS 与安卓播放器上报的「此刻正在听」及本地 7/30/90 天听歌统计 | 零额外容器；不限于网易云（QQ 音乐、Spotify、Apple Music、本地播放器均支持） | 音乐页无网易云歌单/喜欢/历史排行；客户端未附带封面时无法自动补全封面和跳转链接 |
| **Go 服务端直接内嵌加密协议** | 同 `api-enhanced` | 单容器部署 | 网易云风控参数、匿名 Token 和接口签名经常变动，自行维护成本高、易失效 |
| **Last.fm / ListenBrainz 等开放平台** | 跨平台听歌历史（Scrobble） | 协议开放、有官方 API、不受单一平台限制 | 无法读取网易云歌单/红心，且 `hongtang-live` 目前未内置接入 |

**结论**：
- 如果你**只需要**「此刻正在听」和本地听歌记录统计，**可以跳过本教程**，只配对电脑/手机客户端即可使用。
- 如果你想要完整的**音乐页（歌单、红心喜欢、最近播放、听歌排行）**以及自动补全封面与网易云曲目链接，**与 `hongtang-live` 同机 Docker 内网部署 `api-enhanced` 是目前最稳定、最省心的方案**。

> **架构提示**：`hongtang-live` 已自带接口白名单代理与服务器端快照缓存（`data/ne-cache.json`），所有访客请求都只读本地快照。因此 `api-enhanced` **不需要暴露到公网**，放在同一台机器的 Docker 内网里仅供 `hongtang-live` 调用即可。

---

## 二、部署 `api-enhanced`

以下提供三种部署方式，**强烈推荐方式 1（同机 Docker Compose）**。

### 方式 1：与 `hongtang-live` 同机 Docker Compose 部署（推荐）

#### 做法 A：直接并入 `deploy/compose.yml`（同一 Docker 网络）

在你的 `compose.yml` 的 `services:` 下新增 `ncm-api` 服务：

```yaml
services:
  hongtang-live:
    # ...原有配置保持不变...
    depends_on:
      - ncm-api

  ncm-api:
    image: moefurina/ncm-api:latest
    container_name: ncm-api
    restart: unless-stopped
    mem_limit: 256m
    pids_limit: 64
    security_opt:
      - no-new-privileges:true
    environment:
      - PORT=3000
      # 清空代理环境变量，避免容器继承宿主代理导致网易云请求异常
      - http_proxy=
      - https_proxy=
      - HTTP_PROXY=
      - HTTPS_PROXY=
    # 仅需同网络内网访问，无需映射公网端口；若需本机调试可取消下面两行注释：
    # ports:
    #   - "127.0.0.1:3000:3000"
```

启动服务：

```sh
docker compose pull && docker compose up -d
```

此时两个容器位于同一个 Docker Compose 网络中，`hongtang-live` 后台直接填：

```text
http://ncm-api:3000
```

#### 做法 B：单独运行 `ncm-api` 容器

如果你把 `ncm-api` 放在独立的 Compose 文件里，建议仅绑定到宿主机回环地址或局域网端口：

```sh
docker run -d \
  --name ncm-api \
  --restart unless-stopped \
  -p 127.0.0.1:3000:3000 \
  -e http_proxy= \
  -e https_proxy= \
  moefurina/ncm-api:latest
```

因为 `deploy/compose.yml` 已配置 `host.docker.internal:host-gateway`，此时在 `hongtang-live` 后台可填：
- 若 `ncm-api` 绑定了宿主机局域网端口（如 `-p 3000:3000`）：填 `http://host.docker.internal:3000` 或 `http://<宿主机内网IP>:3000`。
- 若仅绑定了 `127.0.0.1:3000`：建议把两个容器接入同一个自定义 Docker 网络，用容器名 `http://ncm-api:3000` 访问。

#### 从官方源码自行构建镜像（可选）

如果不想直接拉取预构建镜像，可以从官方仓库本地构建：

```sh
git clone https://github.com/neteasecloudmusicapienhanced/api-enhanced.git
cd api-enhanced
docker build -t ncm-api:local .
```

再将上面 Compose 中的 `image:` 改为 `ncm-api:local` 即可。

---

### 方式 2：Node.js / pnpm 直接运行（无 Docker）

需要 **Node.js 22+**（推荐使用 `pnpm`）：

```sh
git clone https://github.com/neteasecloudmusicapienhanced/api-enhanced.git
cd api-enhanced
pnpm i
PORT=3000 node app.js
```

可用 `systemd` 或 `pm2` 做后台守护；若 `hongtang-live` 跑在 Docker 中，请确保该端口可被容器通过 `host.docker.internal:3000` 访问。

---

### 方式 3：Vercel 无服务器部署（备选，不优先推荐）

若没有常驻服务器，也可以 Fork 官方仓库或使用 [api-vercel-init](https://github.com/NeteaseCloudMusicApiEnhanced/api-vercel-init)，在 Vercel 新建项目（Framework Preset 选 `Other`）直接部署，得到一个 `https://<你的项目>.vercel.app` 地址。

> **注意**：Vercel 节点位于海外，国内访问延迟较高，且海外 IP 更容易触发网易云登录风控（如二维码无法确认、返回 `-462` / `8821` 等）。能同机自建时优先使用方式 1。

---

## 三、验证 API 是否正常运行

部署完成后，先确认接口能正常响应 JSON（以本机 3000 端口或容器内检查为例）：

```sh
# 若在同一 compose 网络中，直接从 hongtang-live 容器内测试最准：
docker exec hongtang-live wget -qO- "http://ncm-api:3000/toplist" | head -c 200
```

若宿主机映射了 `3000` 端口，也可以直接执行：

```sh
curl -s "http://127.0.0.1:3000/toplist" | head -c 200
```

看到 `{"code":200,...}` 说明 API 服务正常。

---

## 四、在 `hongtang-live` 中接入并扫码绑定

1. 登录管理后台 `https://<你的域名>/admin`，找到 **「网易云音乐」** 区块：
   - **API 地址（NeteaseCloudMusicApi）**：填入 `http://ncm-api:3000`（同网络容器）或你的实际地址，末尾不要加斜杠。
   - **歌单与收藏刷新间隔（小时）**：默认 `12` 小时即可（最近播放固定每 1 小时刷新，听歌排行固定每 6 小时刷新）。
   - **重新绑定口令 `bind_key`（可选）**：平时留空即可；你处于管理员登录态时可直接换绑，只有想在不登后台时从首页临时换绑才需要设置。
   - 勾选 **「记录设备上报的『正在听』曲目（使用上述接口补全封面与链接）」**。
   - 点击页面底部 **「保存配置」**。

2. **绑定站点网易云账号**：
   - 在同一个区块点击 **「前往扫码绑定（首页 → 账户）」**（或直接打开 `https://<你的域名>/#account`）。
   - 点击登录，用手机 **网易云音乐 App** 扫描二维码并在手机上确认。
   - 绑定成功后，Cookie 会以 `600` 权限持久化保存在 `data/owner.json`，**不会发给普通访客浏览器**；重启容器也不需要重新扫码。
   - 绑定后约 15 秒，服务端会自动在后台逐项拉取快照（请求间隔数秒，降低风控风险），完成后即可在首页 **「音乐」** 页查看歌单、喜欢、最近播放与排行。

---

## 五、常见问题排查

1. **后台显示「上游超时」或二维码加载失败**
   - 检查 `hongtang-live` 容器是否真的能连上填写的 API 地址（用第三节的 `docker exec` 命令实测）。
   - 切勿在 `hongtang-live` 容器里填 `http://127.0.0.1:3000`——容器内的 `127.0.0.1` 指的是 `hongtang-live` 自己，不是宿主机或 `ncm-api` 容器！应填 `http://ncm-api:3000` 或 `http://host.docker.internal:3000`。
   - 检查 `ncm-api` 容器是否继承了宿主机的 `http_proxy` / `https_proxy`，按方式 1 清空即可。

2. **扫码后提示风控 / 无法确认登录**
   - 确认运行 `ncm-api` 的出口 IP 是正常的国内家庭宽带或常用节点，避免使用海外机房 / 公共代理出口。
   - 若刚换过 IP 或频繁重试，等待几分钟再重新扫码。

3. **运行一段时间后后台提示「cookie 失效，已解绑」**
   - 网易云会定期让长期会话过期，或在修改密码 / 手机端踢出设备后使 Cookie 失效。
   - 只需要重新登录 `/admin`，点击「前往扫码绑定（首页 → 账户）」再扫一次即可恢复，历史统计数据不会丢失。

4. **「此刻」正在听没有封面？**
   - 先确认 `/admin` →「网易云音乐」已填好有效的 API 地址，且勾选了「记录设备上报的『正在听』曲目」。
   - 若播放的是本地同人曲 / 网易云未收录曲目，系统仍会记录歌名和歌手，仅跳过封面补全。
