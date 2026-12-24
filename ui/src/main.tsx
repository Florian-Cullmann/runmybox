import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import logo from './brand/runmybox-on-dark.svg'
import styles from './Preview.module.css'

function Preview() {
  return (
    <main className={styles.preview}>
      <h1>
        <img src={logo} alt="RunMyBox" width="1350" height="250" />
      </h1>
      <p className={styles.status}>Local UI preview</p>
    </main>
  )
}

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <Preview />
  </StrictMode>,
)
