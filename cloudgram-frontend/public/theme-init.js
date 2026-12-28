// 首屏应用主题，避免加载完成前闪烁：优先本地保存的选择，否则跟随设备系统外观。
// 独立文件而非内联脚本，前端入口才能启用严格 CSP（script-src 'self'）
;(function () {
  try {
    var stored = localStorage.getItem('cloudgram-theme')
    var theme =
      stored === 'light' || stored === 'dark'
        ? stored
        : window.matchMedia('(prefers-color-scheme: light)').matches
          ? 'light'
          : 'dark'
    document.documentElement.dataset.theme = theme
  } catch (e) {}
})()
