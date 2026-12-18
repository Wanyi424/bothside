import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import './theme'
import App from './App'
import './styles/theme.css'
import './styles/controls.css'
import './styles/sheets.css'
import './styles/pages.css'
import './styles/desk.css'
import './styles/board.css'
import './styles/responsive.css'
import './styles/marks.css'
import './styles/journal.css'
import './styles/terminal.css'
import './styles/picker.css'
import './styles/layers.css'
import './styles/preferences.css'
import './styles/setup.css'
import './styles/connection.css'

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <App />
  </StrictMode>,
)
import './styles/devices.css'
import './styles/deviceRail.css'
import './styles/flows.css'
import './styles/manager.css'
