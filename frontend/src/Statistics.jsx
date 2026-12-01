import { useCallback, useState } from "react"
import { ChevronLeft, ChevronRight, RefreshCw } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Notice, tiiny, useTiinyQuery } from "./shared"
import { localFormatter, t } from "./i18n"

const weekdays = ["월", "화", "수", "목", "금", "토", "일"]
const modelColors = ["var(--chart-1)", "var(--chart-2)", "var(--chart-3)", "var(--chart-4)", "var(--chart-5)"]
const otherColor = "var(--chart-other)"

function weekStart(offset) {
  const date = new Date()
  date.setHours(12, 0, 0, 0)
  date.setDate(date.getDate() - (date.getDay() + 6) % 7 + offset * 7)
  return [date.getFullYear(), String(date.getMonth() + 1).padStart(2, "0"), String(date.getDate()).padStart(2, "0")].join("-")
}

function parseDay(date) {
  return new Date(`${date}T12:00:00`)
}

function sortedModels(entries) {
  return entries.filter(([, tokens]) => tokens > 0).sort(([a, x], [b, y]) => y - x || a.localeCompare(b))
}

function tokenCount(value) {
  return localFormatter(Intl.NumberFormat, { maximumFractionDigits: 2 }).format(value)
}

export function Statistics({ active }) {
  const [offset, setOffset] = useState(0)
  const [selectedDay, setSelectedDay] = useState("")
  const start = weekStart(offset)
  const end = parseDay(start)
  const range = localFormatter(Intl.DateTimeFormat, { year: "numeric", month: "short", day: "numeric" })
  end.setDate(end.getDate() + 6)
  const request = useCallback(async () => ({ start, statistics: await tiiny.UsageStatistics(start) }), [start])
  const { data, error, loading, refresh } = useTiinyQuery(request, active)
  const statistics = data?.start === start ? data.statistics : null

  function changeWeek(next) {
    setSelectedDay("")
    setOffset(next)
  }

  return (
    <>
      <div className="page-heading">
        <h1>{t("통계")}</h1>
        <Button variant="outline" onClick={refresh} disabled={loading}>
          <RefreshCw data-icon="inline-start" className={loading ? "animate-spin" : undefined} />{t("새로고침")}</Button>
      </div>
      {error && <Notice action={refresh}>{error}</Notice>}
      <section className="surface usage-panel" aria-labelledby="weekly-usage-title">
        <div className="surface-heading usage-week-heading">
          <h2 id="weekly-usage-title">{t("주간 토큰 사용량")}</h2>
          <div className="usage-week-controls" role="group" aria-label={t("조회 주간")}>
            <span aria-live="polite">{range.formatRange(parseDay(start), end)}</span>
            <Button variant="outline" size="icon-sm" aria-label={t("지난 주")} onClick={() => changeWeek(offset - 1)}><ChevronLeft /></Button>
            <Button variant="outline" size="sm" disabled={offset === 0} onClick={() => changeWeek(0)}>{t("이번 주")}</Button>
            <Button variant="outline" size="icon-sm" aria-label={t("다음 주")} disabled={offset === 0} onClick={() => changeWeek(offset + 1)}><ChevronRight /></Button>
          </div>
        </div>
        <div className="surface-inset">
          {statistics?.weeklyError ? <Notice action={refresh}>{statistics.weeklyError}</Notice>
            : statistics ? <WeeklyUsage days={statistics.days} selected={selectedDay} onSelect={setSelectedDay} />
              : !error && <p className="quiet" role="status">{t("주간 사용량을 불러오는 중입니다.")}</p>}
        </div>
      </section>
      <section className="surface usage-panel" aria-labelledby="agent-usage-title">
        <div className="surface-heading"><h2 id="agent-usage-title">{t("에이전트별 사용량")}</h2></div>
        {statistics?.agentsError ? <div className="surface-inset"><Notice action={refresh}>{statistics.agentsError}</Notice></div>
          : statistics ? <AgentUsage agents={statistics.agents} />
            : !error && <p className="surface-inset quiet" role="status">{t("에이전트별 사용량을 불러오는 중입니다.")}</p>}
      </section>
    </>
  )
}

function WeeklyUsage({ days, selected, onSelect }) {
  const compactNumber = localFormatter(Intl.NumberFormat, { notation: "compact", maximumFractionDigits: 1 })
  const shortDay = localFormatter(Intl.DateTimeFormat, { month: "short", day: "numeric", weekday: "short" })
  const totals = new Map()
  const rows = days.map(({ date, models }) => {
    const entries = Object.entries(models)
    let total = 0
    for (const [name, tokens] of entries) {
      totals.set(name, (totals.get(name) ?? 0) + tokens)
      total += tokens
    }
    return { date, models, total }
  })
  const total = rows.reduce((sum, day) => sum + day.total, 0)
  if (!total) return <p className="quiet">{t("이 주에는 토큰 사용 기록이 없습니다.")}</p>

  const models = sortedModels([...totals])
  const featured = models.slice(0, modelColors.length)
  const hasOther = models.length > featured.length
  const peak = Math.max(...rows.map((day) => day.total))
  const step = 10 ** Math.floor(Math.log10(peak))
  const scale = Math.ceil(peak / (2 * step)) * 2 * step
  const day = rows.find(({ date }) => date === selected)
  const breakdown = day ? sortedModels(Object.entries(day.models)) : models

  return (
    <>
      <p className="usage-total"><strong>{tokenCount(total)}</strong>{" "}{t("토큰")}</p>
      <div className="usage-chart" role="group" aria-label={t("일별 토큰 사용량")}>
        <div className="usage-axis" aria-hidden="true">
          {[scale, scale / 2, 0].map((value) => <span key={value}>{compactNumber.format(value)}</span>)}
        </div>
        <div className="usage-plot">
          {rows.map(({ date, models: dayModels, total: dayTotal }) => {
            const segments = featured.map(([name]) => Object.hasOwn(dayModels, name) ? dayModels[name] : 0)
            const other = dayTotal - segments.reduce((sum, value) => sum + value, 0)
            const label = t("{0}: {1}", shortDay.format(parseDay(date)), t("{0} 토큰", tokenCount(dayTotal)))
            return (
              <button key={date} type="button" className="usage-day" aria-label={label} aria-pressed={selected === date}
                title={label} onClick={() => onSelect(selected === date ? "" : date)}>
                {dayTotal > 0 && <span className="usage-stack" style={{ height: `${dayTotal / scale * 100}%` }} aria-hidden="true">
                  {segments.map((count, index) => count > 0 && <span key={featured[index][0]} style={{ height: `${count / dayTotal * 100}%`, backgroundColor: modelColors[index] }} />)}
                  {hasOther && other > 0 && <span style={{ height: `${other / dayTotal * 100}%`, backgroundColor: otherColor }} />}
                </span>}
              </button>
            )
          })}
        </div>
        <div className="usage-weekdays" aria-hidden="true">{weekdays.map((day) => <span key={day}>{t(day)}</span>)}</div>
      </div>
      <ul className="usage-legend" aria-label={t("차트에서 표시한 모델")}>
        {featured.map(([name], index) => <li key={name}><span style={{ backgroundColor: modelColors[index] }} aria-hidden="true" />{name}</li>)}
        {hasOther && <li><span style={{ backgroundColor: otherColor }} aria-hidden="true" />{t("기타 모델")}</li>}
      </ul>
      <details key={selected} className="usage-models" open={Boolean(day)}>
        <summary>{day ? t("{0} 모델별 사용량", shortDay.format(parseDay(day.date))) : t("주간 모델별 사용량")}</summary>
        {breakdown.length ? <ModelUsage models={breakdown} /> : <p className="quiet">{t("이 날에는 토큰 사용 기록이 없습니다.")}</p>}
      </details>
    </>
  )
}

function AgentUsage({ agents }) {
  return agents.length ? (
    <div className="table-scroll">
      <table className="data-table usage-details">
        <thead><tr><th scope="col">{t("에이전트")}</th><th scope="col">{t("토큰")}</th><th scope="col">{t("모델별 사용량")}</th></tr></thead>
        <tbody>{agents.map(({ name, totalTokens, models }) => {
          const breakdown = sortedModels(Object.entries(models))
          return (
            <tr key={name}>
              <td>{name}</td>
              <td>{tokenCount(totalTokens)}</td>
              <td>{breakdown.length ? (
                <details><summary>{t("모델 {0}개", tokenCount(breakdown.length))}</summary><ModelUsage models={breakdown} /></details>
              ) : "—"}</td>
            </tr>
          )
        })}</tbody>
      </table>
    </div>
  ) : <p className="surface-inset quiet">{t("이 주에는 에이전트 사용 기록이 없습니다.")}</p>
}

function ModelUsage({ models }) {
  return <dl className="usage-breakdown">{models.map(([name, tokens]) => (
    <div key={name}><dt>{name}</dt><dd>{t("{0} 토큰", tokenCount(tokens))}</dd></div>
  ))}</dl>
}
