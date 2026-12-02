import { useState } from "react"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { localFormatter, t } from "./i18n"
import { Notice, errorMessage, tiiny } from "./shared"

export function DeviceTasks({ status }) {
  const [target, setTarget] = useState(null)
  const [pending, setPending] = useState(false)
  const [error, setError] = useState("")
  const [accepted, setAccepted] = useState(false)
  const tasks = status.error ? [] : status.data?.tasks ?? []
  const count = tasks.reduce((total, task) => total + task.count, 0)
  const formatter = localFormatter(Intl.DateTimeFormat, { dateStyle: "short", timeStyle: "medium" })
  const emptyMessage = status.error ? "장치 상태를 불러올 수 없습니다."
    : !status.data ? "장치에서 작업을 불러오고 있습니다."
      : status.data.tasksAvailable ? "실행 중인 작업이 없습니다." : "장치에서 작업 목록을 제공하지 않습니다."

  function select(model) {
    setError("")
    setAccepted(false)
    setTarget(model)
  }

  async function interrupt() {
    if (target === null || pending) return
    setPending(true)
    setError("")
    try {
      await tiiny.InterruptTasks(target, target === "")
      setTarget(null)
      setAccepted(true)
      void status.refresh()
    } catch (error) {
      setError(errorMessage(error))
    } finally {
      setPending(false)
    }
  }

  return (
    <section className="surface" aria-labelledby="tasks-title">
      <div className="surface-heading management-heading">
        <h2 id="tasks-title">{t("실행 중인 작업")}</h2>
        {!status.error && status.data?.tasksAvailable && <div className="toolbar-actions">
          <Badge variant="secondary">{t("작업 {0}건", count)}</Badge>
          {tasks.length > 0 && <Button size="sm" variant="outline" onClick={() => select("")}>{t("모든 작업 중단")}</Button>}
        </div>}
      </div>
      {accepted && <p className="surface-inset quiet" role="status">{t("작업 중단 요청을 보냈습니다.")}</p>}
      {!status.error && status.data?.tasksError ? <div className="surface-inset"><Notice action={status.refresh}>{status.data.tasksError}</Notice></div> : (
        <div className="table-scroll"><table className="data-table tasks-table">
          <thead><tr><th>{t("작업")}</th><th>{t("모델 ID")}</th><th>{t("시작 시각")}</th><th>{t("제어")}</th></tr></thead>
          <tbody>
            {tasks.map((task, index) => {
              const timestamp = Date.parse(task.startedAt)
              return <tr key={`${task.name}:${task.model}:${task.startedAt}:${index}`}>
                <td>{task.name || "—"}{task.count > 1 && <small>{t("동시 요청 {0}건", task.count)}</small>}</td>
                <td>{task.model || "—"}</td>
                <td>{Number.isFinite(timestamp) ? <time dateTime={task.startedAt}>{formatter.format(timestamp)}</time> : "—"}</td>
                <td>{task.model && <Button variant="ghost" size="sm" aria-label={t("{0} 작업 중단", task.model)}
                  onClick={() => select(task.model)}>{t("중단")}</Button>}</td>
              </tr>
            })}
            {!tasks.length && <tr><td colSpan={4} className="table-empty">{t(emptyMessage)}</td></tr>}
          </tbody>
        </table></div>
      )}
      <Dialog open={target !== null} onOpenChange={(open) => { if (!open && !pending) setTarget(null) }}>
        <DialogContent showCloseButton={false}>
          <DialogHeader>
            <DialogTitle>{target ? t("모델 작업 중단") : t("모든 작업 중단")}</DialogTitle>
            <DialogDescription>{target ? t("{0} 모델에서 실행 중인 추론을 모두 중단합니다.", target)
              : t("다른 앱이나 에이전트에서 요청한 추론을 포함해 장치의 모든 추론을 중단합니다.")}</DialogDescription>
          </DialogHeader>
          {error && <Notice>{error}</Notice>}
          <DialogFooter>
            <Button variant="outline" disabled={pending} onClick={() => setTarget(null)}>{t("취소")}</Button>
            <Button variant="destructive" disabled={pending} onClick={interrupt}>{pending ? t("요청 중") : t("중단")}</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </section>
  )
}
