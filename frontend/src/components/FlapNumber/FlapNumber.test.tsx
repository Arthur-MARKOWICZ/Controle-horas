import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import FlapNumber from './FlapNumber'

describe('FlapNumber', () => {
  it('keeps the full value readable and renders one tile per digit', () => {
    const { container } = render(<FlapNumber value="17:23" />)

    expect(screen.getByText('17:23')).toBeInTheDocument()
    const cells = container.querySelector('[aria-hidden="true"]')
    expect(cells?.children).toHaveLength(5)
    expect(cells?.textContent).toBe('17:23')
  })

  it('renders a typographic minus for negative durations', () => {
    const { container } = render(<FlapNumber value="-2h51" tone="negative" />)

    expect(screen.getByText('-2h51')).toBeInTheDocument()
    expect(container.querySelector('[aria-hidden="true"]')?.textContent).toBe('−2h51')
  })
})
