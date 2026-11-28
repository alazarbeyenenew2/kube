import { fireEvent, render, screen } from '@testing-library/react'
import { useState } from 'react'
import { QuestionView } from './Quiz'
import type { Answer, PublicQuestion } from '../../types/api'

function Harness({ q }: { q: PublicQuestion }) {
  const [a, setA] = useState<Answer | undefined>(q.kind === 'order' ? { order: q.options } : undefined)
  return <><QuestionView q={q} index={0} answer={a} onChange={setA} /><pre data-testid="ans">{JSON.stringify(a)}</pre></>
}

describe('QuestionView', () => {
  it('records multi-select answers', () => {
    render(<Harness q={{ id: 'm', kind: 'multi', prompt: 'Pick', options: ['a', 'b', 'c'] }} />)
    fireEvent.click(screen.getByLabelText('a'))
    fireEvent.click(screen.getByLabelText('c'))
    expect(screen.getByTestId('ans').textContent).toBe('{"selected":[0,2]}')
  })
  it('reorders items with accessible buttons', () => {
    render(<Harness q={{ id: 'o', kind: 'order', prompt: 'Order', options: ['second', 'first'] }} />)
    fireEvent.click(screen.getByLabelText('Move "first" up'))
    expect(screen.getByTestId('ans').textContent).toBe('{"order":["first","second"]}')
  })
  it('shows feedback for a result', () => {
    render(<QuestionView q={{ id: 's', kind: 'single', prompt: 'P', options: ['x', 'y'] }} index={0} answer={undefined} onChange={() => {}}
      result={{ id: 's', description: 'P', passed: false, feedback: 'Not quite.' }} />)
    expect(screen.getByRole('status')).toHaveTextContent('Not quite.')
  })
})
