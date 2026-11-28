// The background location task must be defined before the app registers,
// so Android can run it even when the app UI is not open.
import './src/services/tracker'
import { registerRootComponent } from 'expo'
import App from './App'

registerRootComponent(App)
