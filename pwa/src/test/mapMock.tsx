import { useEffect } from 'react'
import type { MapViewProps } from '../components/MapView'
import { mapPropsRef } from './mapState'

export default function MapViewMock(props: MapViewProps) {
  useEffect(() => {
    mapPropsRef.current = props
  })
  const { onBounds } = props
  useEffect(() => {
    onBounds('106.78,-6.32,106.81,-6.29')
  }, [onBounds])
  return <div data-testid="map" data-picking={String(props.picking)} />
}
