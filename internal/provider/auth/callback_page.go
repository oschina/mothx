package auth

import (
	"html/template"
	"io"
	"sync"
)

type callbackPageData struct {
	Success bool
	Title   string
	Body    string
	Message string
	Status  string
}

var callbackPageTemplate = template.Must(template.New("oauth-callback").Parse(`<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>MothX · Moark</title>
  <style>
    :root {
      color-scheme: light dark;
      --bg: #f5f8f8;
      --card: #ffffff;
      --text: #102a2e;
      --muted: #5d7377;
      --line: #d9e6e6;
      --moth: #008d91;
      --ok: #0d8f78;
      --err: #c73b3b;
      --accent: #087f86;
      --glow: rgba(0, 141, 145, .15);
      --ok-bg: rgba(13, 143, 120, .14);
      --err-bg: rgba(199, 59, 59, .14);
      --hint-bg: rgba(0, 141, 145, .09);
      --err-line: rgba(199, 59, 59, .35);
    }
    @media (prefers-color-scheme: dark) {
      :root {
        --bg: #102023;
        --card: #172b2f;
        --text: #eef8f7;
        --muted: #9bb4b6;
        --line: #284247;
        --moth: #2dd4bf;
        --ok: #55d8b8;
        --err: #ff8f8f;
        --accent: #56d6cc;
        --glow: rgba(45, 212, 191, .12);
        --ok-bg: rgba(85, 216, 184, .14);
        --err-bg: rgba(255, 143, 143, .14);
        --hint-bg: rgba(45, 212, 191, .09);
        --err-line: rgba(255, 143, 143, .35);
      }
    }
    * { box-sizing: border-box; }
    body {
      margin: 0;
      min-height: 100vh;
      display: grid;
      place-items: center;
      background: var(--bg);
      background: radial-gradient(circle at 18% 8%, var(--glow), transparent 34rem), var(--bg);
      color: var(--text);
      font: 15px/1.6 system-ui, -apple-system, "Segoe UI", "PingFang SC", "Microsoft YaHei", sans-serif;
      padding: 24px;
    }
    .card {
      width: min(100%, 480px);
      background: var(--card);
      border: 1px solid var(--line);
      border-radius: 20px;
      padding: 30px;
      box-shadow: 0 22px 70px rgba(0, 60, 70, .12);
    }
    .brands {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      justify-content: center;
      gap: 12px 16px;
      padding-bottom: 24px;
      margin-bottom: 26px;
      border-bottom: 1px solid var(--line);
    }
    .brand {
      display: flex;
      align-items: center;
      gap: 9px;
      font-weight: 700;
      letter-spacing: .01em;
    }
    .mothx-mark { width: 34px; height: 34px; color: var(--moth); }
    .moark-mark { width: 30px; height: 30px; color: #1688c7; }
    .brand-divider { width: 1px; height: 24px; background: var(--line); }
    .status {
      width: 58px;
      height: 58px;
      margin: 0 auto 18px;
      display: grid;
      place-items: center;
      border-radius: 50%;
      background: var(--ok-bg);
      color: var(--ok);
    }
    .status.error { background: var(--err-bg); color: var(--err); }
    .status svg { width: 28px; height: 28px; }
    h1 { font-size: 22px; line-height: 1.3; text-align: center; margin: 0 0 10px; }
    .body { text-align: center; color: var(--muted); margin: 0 auto 18px; max-width: 34em; }
    .close-hint {
      text-align: center;
      padding: 10px 12px;
      border-radius: 10px;
      background: var(--hint-bg);
      color: var(--text);
      font-size: 13px;
    }
    .error-box {
      margin-top: 18px;
      padding: 12px 14px;
      border: 1px solid var(--err-line);
      border-radius: 12px;
      background: var(--err-bg);
      text-align: left;
    }
    .error-box .label { font-size: 12px; font-weight: 700; color: var(--err); margin-bottom: 4px; }
    .error-box .message { overflow-wrap: anywhere; white-space: pre-wrap; }
    .status-code { margin-top: 8px; color: var(--muted); font-size: 12px; }
    .foot { text-align: center; margin-top: 22px; color: var(--muted); font-size: 12px; }
    .accent { color: var(--accent); }
  </style>
</head>
<body>
  <main class="card">
    <div class="brands" aria-label="MothX and Moark">
      <span class="brand">
        <svg class="mothx-mark" viewBox="0 0 128 128" role="img" aria-label="MothX">
          <path fill="currentColor" d="M19 72Q41 73 61 71L48 95C39 110 13 103 19 75Z"/>
          <g transform="translate(128 0) scale(-1 1)"><path fill="currentColor" d="M19 72Q41 73 61 71L48 95C39 110 13 103 19 75Z"/></g>
          <path fill="currentColor" d="M5 42C5 13 34 21 64 49C82 66 108 69 108 42V40H122.97L123 42C123 84 84 88 64 70C39 48 20 30 20 42V44H5.03Z"/>
          <g transform="translate(128 0) scale(-1 1)"><path fill="currentColor" d="M5 42C5 13 34 21 64 49C82 66 108 69 108 42H123C123 84 84 88 64 70C39 48 20 30 20 42Z"/></g>
          <path fill="currentColor" d="M64 23l9 9 -9 9 -9 -9Z"/>
        </svg>
        <span>MothX</span>
      </span>
      <span class="brand-divider" aria-hidden="true"></span>
      <span class="brand">
        <svg class="moark-mark" viewBox="0 0 120 120" role="img" aria-label="Moark">
          <path fill="currentColor" d="M110.561 27.6821C116.535 37.0102 120 48.1008 120 60.0005C120 93.1374 93.137 120 60 120C59.4936 120 58.9887 119.993 58.4854 119.981L57.8867 118.738C53.2311 108.921 50.1339 98.5554 46.7891 86.2603C55.5088 82.6248 63.1963 79.3931 70.9062 75.5151C72.2677 79.5662 73.7127 83.5392 75.2256 87.5278C76.6376 91.25 80.1903 89.6976 79 85.7505C77.6949 81.423 76.4936 77.2551 75.3984 73.1802C81.1943 70.0662 87.1178 66.4795 93.6055 61.978C101.083 56.1187 96.6461 56.2605 92.0449 58.5659C87.2527 60.9671 81.1756 63.852 73.8438 67.1479C71.7366 58.5822 70.1474 50.2806 69.167 41.5649C68.9034 39.2218 68.6642 36.7561 68.4551 34.2183C81.1535 31.3689 94.975 29.0863 110.561 27.6821ZM40.6221 88.769C44.802 101.15 49.7762 112.363 53.7627 119.678C37.0372 117.951 22.351 109.354 12.5732 96.7554C21.7757 94.8052 31.3212 92.3275 40.6221 88.769ZM59.8115 0.00146484C59.2791 8.78184 59.5165 19.9702 60.5713 29.7388C52.1249 31.2326 44.1679 33.0214 36.4775 35.1138C36.1456 31.2784 35.9785 27.7733 35.9785 24.7251C35.9784 22.5161 34.1866 20.7251 31.9775 20.7251C29.7687 20.7254 27.9777 22.5163 27.9775 24.7251C27.9775 28.4366 28.2867 32.6957 28.8428 37.3169C25.008 38.4862 21.2222 39.7327 17.458 41.064C15.3753 41.8005 14.2839 44.0867 15.0205 46.1694C15.7573 48.2518 18.0424 49.3425 20.125 48.606C23.3792 47.4551 26.6546 46.3172 29.9678 45.1987C31.5664 55.0038 34.003 65.8286 36.8105 76.2466C37.3004 78.0643 37.8184 79.877 38.3584 81.6763C28.0246 85.2379 17.4785 88.1324 7.83398 89.6616C2.84899 80.9133 5.15257e-05 70.7898 0 60.0005C0 26.9263 26.7611 0.103097 59.8115 0.00146484ZM61.3799 35.8931C61.7772 38.412 62.2384 40.7536 62.7676 42.8315C64.3385 52.6323 66.4442 61.2292 68.9209 69.3394C64.8155 71.1485 60.3706 73.0653 55.5898 75.0776C52.1233 76.5368 48.5491 77.961 44.918 79.3198C44.4677 77.639 44.0084 75.9218 43.5352 74.1655C40.6342 63.4007 38.5446 52.43 37.3076 42.7798C44.9985 40.312 52.9542 37.9844 61.3799 35.8931ZM67.7881 0.501465C84.4699 2.66367 99.0024 11.6769 108.47 24.6274C93.5172 25.383 80.2423 26.6684 68.043 28.5161C67.4353 18.7925 67.2786 8.58846 67.7881 0.501465Z"/>
        </svg>
        <span>Moark</span>
      </span>
    </div>
    <div class="status {{if not .Success}}error{{end}}" aria-hidden="true">
      {{if .Success}}
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M20 6 9 17l-5-5"/></svg>
      {{else}}
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 8v5"/><path d="M12 17h.01"/><path d="M10.3 3.7 2.4 17.3A2 2 0 0 0 4.1 20h15.8a2 2 0 0 0 1.7-2.7L13.7 3.7a2 2 0 0 0-3.4 0Z"/></svg>
      {{end}}
    </div>
    <h1>{{.Title}}</h1>
    <p class="body">{{.Body}}</p>
    <div class="close-hint">{{if .Success}}You can close this tab and return to MothX. 可以关闭此页面并返回 MothX。{{else}}You can close this tab and return to MothX to try again. 可以关闭此页面，返回 MothX 重试。{{end}}</div>
    {{if .Message}}
    <div class="error-box" role="alert" aria-live="polite">
      <div class="label">Error details / 错误信息</div>
      <div class="message">{{.Message}}</div>
      {{if .Status}}<div class="status-code">{{.Status}}</div>{{end}}
    </div>
    {{end}}
    <div class="foot"><span class="accent">MothX</span> × Moark OAuth</div>
  </main>
</body>
</html>
`))

var callbackPageMu sync.Mutex

func writeCallbackPage(w io.Writer, data callbackPageData) {
	callbackPageMu.Lock()
	defer callbackPageMu.Unlock()
	_ = callbackPageTemplate.Execute(w, data)
}

func writeCallbackError(w io.Writer, detail, title, body, message string) {
	writeCallbackPage(w, callbackPageData{
		Title:   title,
		Body:    body,
		Message: message,
		Status:  detail,
	})
}
