async origin => {
  if (location.origin !== origin || !document.body.innerText.includes('正在发布')) return ''
  const qr = () => document.querySelector('img.uc-ui-verify_qr-verify_main_qr-img')
  const options = [...document.querySelectorAll('.uc-ui-verify_footer .href')].filter(e => e.innerText.trim() === '使用原设备扫码')
  if (!qr() && options.length === 1) options[0].click()
  for (let i = 0; i < 20; i++) {
    if (qr()?.complete && qr().naturalWidth && !document.body.innerText.includes('二维码失效')) return qr().src
    await new Promise(resolve => setTimeout(resolve, 200))
  }
  return ''
}
