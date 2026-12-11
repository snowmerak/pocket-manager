import { useEffect, useLayoutEffect, useRef, useState } from "react"
import { Events } from "@wailsio/runtime"
import { Archive, Box, ChartNoAxesColumn, LogOut, MessageSquare, Monitor, Moon, Settings as SettingsIcon, Sun } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Devices, DeviceStatus } from "./Devices"
import { Models } from "./Models"
import { Inference } from "./Inference"
import { Settings } from "./Settings"
import { Statistics } from "./Statistics"
import { Vault } from "./Vault"
import { Notice, tiiny, errorMessage } from "./shared"
import { useTheme } from "./theme"
import { t, useLanguage } from "./i18n"

const appName = "Pocket Manager"
const pages = [
  { id: "devices", name: "장치", icon: Monitor },
  { id: "models", name: "모델", icon: Box },
  { id: "inference", name: "추론", icon: MessageSquare },
  { id: "vault", name: "Vault", icon: Archive },
  { id: "statistics", name: "통계", icon: ChartNoAxesColumn },
  { id: "settings", name: "설정", icon: SettingsIcon },
]

export default function App() {
  const language = useLanguage()
  const appearance = useTheme()
  const { dark, selectTheme } = appearance
  const [page, setPage] = useState("devices")
  const [device, setDevice] = useState(null)
  const [disconnecting, setDisconnecting] = useState(false)
  const [lastAddress, setLastAddress] = useState("")
  const [connectionMessage, setConnectionMessage] = useState("")
  const [error, setError] = useState("")
  const content = useRef(null)

  useEffect(() => {
    void Events.Emit("pocket-manager:tray-labels", {
      open: t("창 열기"),
      quit: t("Pocket Manager 종료"),
    }).catch(() => {})
  }, [language.locale])

  useLayoutEffect(() => {
    content.current.scrollTop = 0
  }, [page, device])

  async function disconnect() {
    setDisconnecting(true)
    setError("")
    try {
      await tiiny.Disconnect()
      setLastAddress(device.addresses[0])
      setDevice(null)
      setPage((current) => current === "settings" ? current : "devices")
    } catch (error) {
      setError(errorMessage(error))
    } finally {
      setDisconnecting(false)
    }
  }

  function onConnect(nextDevice) {
    setConnectionMessage("")
    setDevice(nextDevice)
  }

  function endConnection(message) {
    setLastAddress(device.addresses[0])
    setConnectionMessage(message)
    setDevice(null)
    setPage("devices")
  }

  function onPowerAccepted(action) {
    endConnection(action === "restart" ? "재시작 요청을 보냈습니다. 장치가 켜지면 다시 연결하세요."
      : "종료 요청을 보냈습니다. 장치 표시등이 꺼질 때까지 전원을 유지하세요.")
  }

  return (
    <div className="app-shell">
      <header className="app-header">
        <div className="brand"><img className="brand-icon" src="/pocket-manager-icon.png" alt="" />{appName}</div>
        <div className="header-actions">
          <div className="connection-indicator" role="status">
            <span className={device ? "connection-dot connected" : "connection-dot"} aria-hidden="true" />
            {device ? (
              <div className="connection-details">
                <span className="sr-only">{t("연결된 장치")}</span>
                <span className="connection-device" title={device.name}>{device.name}</span>
                <span className="connection-separator" aria-hidden="true">·</span>
                <span className="connection-address" title={device.addresses[0]}>{device.addresses[0]}</span>
              </div>
            ) : <span>{t("연결 안됨")}</span>}
          </div>
          <Button variant="outline" size="icon" aria-label={t("다크 모드")} aria-pressed={dark}
            title={dark ? t("라이트 모드로 전환") : t("다크 모드로 전환")} onClick={() => selectTheme(dark ? "light" : "dark")}>
            {dark ? <Sun aria-hidden="true" /> : <Moon aria-hidden="true" />}
          </Button>
        </div>
      </header>
      <aside className="app-sidebar">
        <nav aria-label={appName}>
          {pages.map(({ id, name, icon: Icon }) => (
            <button key={id} type="button" className="nav-item" aria-current={page === id ? "page" : undefined} onClick={() => setPage(id)}>
              <Icon size={19} aria-hidden="true" />
              {t(name)}
            </button>
          ))}
        </nav>
        {device && (
          <div className="sidebar-footer">
            <Button variant="ghost" className="w-full justify-start" onClick={disconnect} disabled={disconnecting}>
              <LogOut data-icon="inline-start" />{t("연결 해제")}</Button>
          </div>
        )}
      </aside>
      <main className="workspace-scroll" ref={content} tabIndex={0} aria-label={t("본문")}>
        <div className={device && page === "inference" ? "workspace workspace-inference" : "workspace"}>
          {error && <Notice>{error}</Notice>}
          {connectionMessage && <p className="operation-status" role="status">{t(connectionMessage)}</p>}
          {page === "settings" && <Settings appearance={appearance} language={language.preference} />}
          {device ? (
            <>
              <div hidden={page !== "devices"}><DeviceStatus device={device} active={page === "devices"} onPowerAccepted={onPowerAccepted}
                onPasswordChanged={() => endConnection("비밀번호를 변경했습니다. 새 비밀번호로 다시 연결하세요.")} /></div>
              <div hidden={page !== "models"}><Models active={page === "models"} /></div>
              <div className="inference-page" hidden={page !== "inference"}><Inference active={page === "inference"} address={device.addresses[0]} /></div>
              <div hidden={page !== "vault"}><Vault active={page === "vault"} /></div>
              <div hidden={page !== "statistics"}><Statistics active={page === "statistics"} /></div>
            </>
          ) : page === "devices" ? (
            <Devices onConnect={onConnect} initialAddress={lastAddress} />
          ) : page !== "settings" && (
            <>
              <h1>{t(pages.find(({ id }) => page === id).name)}</h1>
              <div className="surface empty-state">
                <p>{t("Tiiny 장치에 연결하면 이 화면을 사용할 수 있습니다.")}</p>
                <Button onClick={() => setPage("devices")}>{t("장치 연결")}</Button>
              </div>
            </>
          )}
        </div>
      </main>
    </div>
  )
}
