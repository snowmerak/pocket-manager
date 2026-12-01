import { Check, Monitor, Moon, Sun } from "lucide-react"
import { palettes } from "./theme"
import { languages, setLanguage, t } from "./i18n"

const modes = [
  { id: "system", label: "시스템 설정", icon: Monitor },
  { id: "light", label: "라이트", icon: Sun },
  { id: "dark", label: "다크", icon: Moon },
]

export function Settings({ appearance, language }) {
  const { theme, palette, selectTheme, selectPalette } = appearance

  return (
    <>
      <div className="page-heading"><h1>{t("설정")}</h1></div>
      <section className="surface appearance-panel" aria-labelledby="language-title">
        <div className="surface-heading"><h2 id="language-title">{t("언어")}</h2></div>
        <div className="surface-inset language-setting">
          <select className="native-select" aria-labelledby="language-title" value={language} onChange={(event) => setLanguage(event.target.value)}>
            <option value="system">{t("시스템 설정")}</option>
            {languages.map(([code, name]) => <option key={code} value={code} lang={code}>{name}</option>)}
          </select>
        </div>
      </section>
      <section className="surface appearance-panel" aria-labelledby="appearance-theme-title">
        <div className="surface-heading"><h2 id="appearance-theme-title">{t("화면 모드")}</h2></div>
        <fieldset className="surface-inset appearance-modes" aria-labelledby="appearance-theme-title">
          {modes.map(({ id, label, icon: Icon }) => (
            <label className="appearance-choice" key={id}>
              <input className="sr-only" type="radio" name="appearance-theme" value={id}
                checked={theme === id} onChange={() => selectTheme(id)} />
              <span className="appearance-option appearance-option-row">
                <Icon size={16} aria-hidden="true" />
                <span className="appearance-option-name">{t(label)}</span>
                <Check className="appearance-check" size={16} aria-hidden="true" />
              </span>
            </label>
          ))}
        </fieldset>
      </section>
      <section className="surface appearance-panel" aria-labelledby="appearance-palette-title">
        <div className="surface-heading"><h2 id="appearance-palette-title">{t("강조색")}</h2></div>
        <fieldset className="surface-inset appearance-palettes" aria-labelledby="appearance-palette-title">
          {palettes.map(({ id, label }) => (
            <label className="appearance-choice" key={id}>
              <input className="sr-only" type="radio" name="appearance-palette" value={id}
                checked={palette === id} onChange={() => selectPalette(id)} />
              <span className="appearance-option appearance-palette">
                <span className="appearance-swatch" data-palette={id} aria-hidden="true" />
                <span className="appearance-option-row">
                  <span className="appearance-option-name">{t(label)}</span>
                  <Check className="appearance-check" size={16} aria-hidden="true" />
                </span>
              </span>
            </label>
          ))}
        </fieldset>
      </section>
    </>
  )
}
