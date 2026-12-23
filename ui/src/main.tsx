import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import box from './box.svg'
import styles from './Preview.module.css'

function Preview() {
  return (
    <main className={styles.preview}>
      <img src={box} alt="" width="72" height="80" />
      <h1>RunMyBox</h1>
      <p className={styles.status}>Local UI preview</p>
    </main>
  )
}

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <Preview />
  </StrictMode>,
)
