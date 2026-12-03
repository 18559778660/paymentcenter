# 编译打包

本机 Windows，编完把文件传到服务器覆盖即可。

## 后端

在 `paymentCenter` 目录：

```powershell
$env:GOOS='linux'; $env:GOARCH='amd64'; $env:CGO_ENABLED='0'; go build -o payment-center .
```

服务器上启动（关终端也继续跑，日志追加到 `app.log`）：

```bash
cd /www/wwwroot/paymyhub.com
chmod +x payment-center
nohup ./payment-center >> app.log 2>&1 &
```

上传新的 `payment-center` 覆盖后，先停再启：

```bash
cd /www/wwwroot/paymyhub.com
pkill -f './payment-center' || true
chmod +x payment-center
nohup ./payment-center >> app.log 2>&1 &
```

## 前端

在 `vbenAdmin` 目录：

```powershell
pnpm --filter @vben/web-antd build
```

上传 `apps/web-antd/dist.zip`，解压到 `/www/wwwroot/paymyhub.com/`（和 `.env`、`payment-center` 同一层），浏览器强制刷新。
