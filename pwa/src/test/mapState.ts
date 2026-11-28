import type { MapViewProps } from '../components/MapView'

/** Latest props given to the mocked map, so tests can "tap" it. */
export const mapPropsRef: { current: MapViewProps | null } = { current: null }
