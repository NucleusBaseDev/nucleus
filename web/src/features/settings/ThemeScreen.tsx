import { LevelScreen } from './LevelScreen'
import { ThemeEditor } from './ThemeEditor'
import settingsScreen from './settingsScreen.module.css'

/** Settings › Theme: a level's theme (FR-72..FR-77). */
export function ThemeScreen() {
  return (
    <LevelScreen title="Theme">
      {(choice, { settings, canEdit }) => {
        const theme = settings.find((s) => s.type === 'theme')
        return theme && <div className={settingsScreen.settingsSection}><ThemeEditor at={choice.at} level={choice.level} setting={theme} canEdit={canEdit} /></div>
      }}
    </LevelScreen>
  )
}
