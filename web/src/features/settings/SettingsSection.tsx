import { useId, type ReactNode } from 'react'
import settingsScreen from './settingsScreen.module.css'
import styles from './LevelScreen.module.css'

/** A titled list of settings. */
export function SettingsSection({ title, children }: { title: string; children: ReactNode }) {
  const id = useId()
  return (
    <section className={settingsScreen.settingsSection} aria-labelledby={id}>
      <h2 className={settingsScreen.sectionTitle} id={id}>
        {title}
      </h2>
      <ul className={styles.settingList}>{children}</ul>
    </section>
  )
}
