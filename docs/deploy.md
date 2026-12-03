# 支付中心部署（最简）

两块：后台接口（Go）+ 管理后台（vben）。建议同一个域名：

- 打开网站 = 管理后台
- `/api` = 支付中心接口（A 站、B 站、后台都走这里）

把下文 `pay.example.com` 换成你的域名。

---

## 1. 服务器准备

- Linux
- MySQL 5.7+
- Nginx
- HTTPS（证书配好）
- 开放 80 / 443

建库：

```sql
CREATE DATABASE payment_center DEFAULT CHARSET utf8mb4;
```

表不用手建，程序启动会自动建。

---

## 2. 部署 Go 接口

本机或服务器编译（Linux 服务器用这个）：

```bash
cd paymentCenter
GOOS=linux GOARCH=amd64 go build -o payment-center .
```

Windows 本机交叉编译后，把 `payment-center` 和 `.env` 传到服务器，例如 `/opt/payment-center/`。

`.env` 改成：

```env
APP_ENV=prod
PAYMENT_CENTER_NAME=payment-center
PAYMENT_CENTER_ADDR=127.0.0.1:8080
GATEWAY_BASE_URL=https://pay.example.com
DB_DSN=用户:密码@tcp(127.0.0.1:3306)/payment_center?charset=utf8mb4&parseTime=true&loc=Local
AUTH_SECRET=换成很长的随机字符串
AUTH_TOKEN_TTL_HOURS=12
ADMIN_USERNAME=admin
ADMIN_PASSWORD=换成强密码
```

`GATEWAY_BASE_URL` 必须是公网 HTTPS 域名，B 站回调、通道网关地址都靠它。

启动：

```bash
cd /opt/payment-center
chmod +x payment-center
nohup ./payment-center > app.log 2>&1 &
```

看日志里有 `listening on 127.0.0.1:8080` 就对了。

---

## 3. 打包管理后台

在 `vbenAdmin`：

改 `apps/web-antd/.env.production`：

```env
VITE_GLOB_API_URL=/api
```

构建：

```bash
pnpm install
pnpm --filter @vben/web-antd build
```

把 `apps/web-antd/dist` 整个传到服务器，例如 `/opt/payment-center/web/`。

---

## 4. Nginx

```nginx
server {
    listen 443 ssl;
    server_name pay.example.com;

    ssl_certificate     /path/to/fullchain.pem;
    ssl_certificate_key /path/to/privkey.pem;

    root /opt/payment-center/web;
    index index.html;

    location /api/ {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }

    location / {
        try_files $uri $uri/ /index.html;
    }
}

server {
    listen 80;
    server_name pay.example.com;
    return 301 https://$host$request_uri;
}
```

`nginx -t` 后 reload。

---

## 5. 验证

1. 浏览器打开 `https://pay.example.com`，用 `.env` 里的管理员登录
2. 通道列表里的网关地址应是 `https://pay.example.com/api/gateway/pay?channel=...`
3. A 站支付接口填这个网关地址
4. B 站要能访问这个域名（更新代码、回写订单都打这里）

---

## 注意

- 改 `.env` 后要重启 Go 进程
- 改前端环境变量后要重新 `build` 再上传 dist
- 防火墙只对外开放 80/443，8080 不要对公网
- 首次登录后马上改管理员密码
