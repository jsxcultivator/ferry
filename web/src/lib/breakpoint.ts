import { useEffect, useState } from 'react'

export type Breakpoint = 'mobile' | 'tablet' | 'desktop'

function compute(width: number): Breakpoint {
  if (width < 768) return 'mobile'
  if (width < 1024) return 'tablet'
  return 'desktop'
}

/** Layout breakpoint per DESIGN.md: desktop ≥1024, tablet 768–1023, mobile <768. */
export function useBreakpoint(): Breakpoint {
  const [bp, setBp] = useState<Breakpoint>(() => (typeof window === 'undefined' ? 'desktop' : compute(window.innerWidth)))
  useEffect(() => {
    const mqMobile = window.matchMedia('(max-width: 767px)')
    const mqTablet = window.matchMedia('(max-width: 1023px)')
    const onChange = () => setBp(compute(window.innerWidth))
    mqMobile.addEventListener('change', onChange)
    mqTablet.addEventListener('change', onChange)
    onChange()
    return () => {
      mqMobile.removeEventListener('change', onChange)
      mqTablet.removeEventListener('change', onChange)
    }
  }, [])
  return bp
}
