import { fireEvent, render, screen } from '@testing-library/react'
import { complete, Terminal } from './Terminal'
import type { ClusterView } from '../../types/api'

const view = {
  pods: [{ name: 'web-abc' }, { name: 'worker-1' }], deployments: [{ name: 'web' }], services: [], configMaps: [], secrets: [],
  nodes: [{ name: 'worker-1' }], files: ['pod.yaml'],
} as unknown as ClusterView

describe('terminal completion', () => {
  it('completes verbs, resources and object names', () => {
    expect(complete('kubectl ge', null)).toEqual(['get'])
    expect(complete('kubectl get dep', null)).toEqual(['deployments'])
    expect(complete('kubectl describe pod we', view)).toEqual(['web-abc'])
    expect(complete('kubectl apply -f p', view)).toEqual(['pod.yaml'])
  })
})

describe('Terminal', () => {
  it('runs commands on Enter and recalls history with arrow keys', () => {
    const onRun = vi.fn()
    render(<Terminal lines={[{ id: 1, kind: 'output', text: 'hello output' }]} busy={false} history={['kubectl get pods']} onRun={onRun} view={view} />)
    expect(screen.getByText('hello output')).toBeInTheDocument()
    const input = screen.getByLabelText('Terminal command input')
    fireEvent.keyDown(input, { key: 'ArrowUp' })
    expect(input).toHaveValue('kubectl get pods')
    fireEvent.keyDown(input, { key: 'Enter' })
    expect(onRun).toHaveBeenCalledWith('kubectl get pods')
    expect(input).toHaveValue('')
  })
})
