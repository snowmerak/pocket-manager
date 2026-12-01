import { useState } from "react"
import { Box, Cpu, LogOut, MessageSquare, Monitor } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Devices, DeviceStatus } from "./Devices"
import { Models } from "./Models"
import { Inference } from "./Inference"
import { Notice, tiiny, errorMessage } from "./shared"

const pages = [
  { id: "devices", name: "장치", icon: Monitor },
  { id: "models", name: "모델", icon: Box },
  { id: "inference", name: "추론", icon: MessageSquare },
]

export default function App() {
  const [page, setPage] = useState("devices")
  const [device, setDevice] = useState(null)
  const [disconnecting, setDisconnecting] = useState(false)
  const [error, setError] = useState("")

  async function disconnect() {
    setDisconnecting(true)
    setError("")
    try {
      await tiiny.Disconnect()
      setDevice(null)
      setPage("devices")
    } catch (error) {
      setError(errorMessage(error))
    } finally {
      setDisconnecting(false)
    }
  }

  return (
    <div className="app-shell">
      <header className="app-header">
        <div className="brand"><span className="brand-icon"><Cpu size={19} /></span>Pocket Viewer</div>
        <div className="connection-indicator" role="status">
          <span className={device ? "connection-dot connected" : "connection-dot"} />
          <span>{device ? `연결됨 · ${device.addresses[0]}` : "연결되지 않음"}</span>
        </div>
      </header>
      <aside className="app-sidebar">
        <nav aria-label="Pocket Viewer">
          {pages.map(({ id, name, icon: Icon }) => (
            <button key={id} type="button" className="nav-item" aria-current={page === id ? "page" : undefined} onClick={() => setPage(id)}>
              <Icon size={19} aria-hidden="true" />
              {name}
            </button>
          ))}
        </nav>
        {device && (
          <div className="sidebar-footer">
            <Button variant="ghost" className="w-full justify-start" onClick={disconnect} disabled={disconnecting}>
              <LogOut data-icon="inline-start" />
              연결 해제
            </Button>
          </div>
        )}
      </aside>
      <main className="workspace">
        {error && <Notice>{error}</Notice>}
        {device ? (
          <>
            <div hidden={page !== "devices"}><DeviceStatus device={device} active={page === "devices"} /></div>
            <div hidden={page !== "models"}><Models active={page === "models"} /></div>
            <div hidden={page !== "inference"}><Inference active={page === "inference"} /></div>
          </>
        ) : page === "devices" ? (
          <Devices onConnect={setDevice} />
        ) : (
          <>
            <h1>{pages.find(({ id }) => page === id).name}</h1>
            <div className="surface empty-state">
              <p>Tiiny 장치에 연결하면 이 화면을 사용할 수 있습니다.</p>
              <Button onClick={() => setPage("devices")}>장치 연결</Button>
            </div>
          </>
        )}
      </main>
    </div>
  )
}
