import * as React from 'react'
import { cn } from '@/lib/utils'

type Variant = 'default' | 'ghost' | 'danger' | 'primary'
type Size = 'sm' | 'md' | 'icon'

const variantClass: Record<Variant, string> = {
  default: 'bg-well text-ink hover:bg-rule',
  ghost: 'bg-transparent text-ink-2 hover:bg-well hover:text-ink',
  primary: 'bg-signal text-white hover:opacity-90',
  danger: 'bg-transparent text-danger hover:bg-well',
}
const sizeClass: Record<Size, string> = {
  sm: 'h-6 px-2 text-[12.5px] gap-1',
  md: 'h-8 px-3 text-[13px] gap-1.5',
  icon: 'h-7 w-7 justify-center',
}

export const Button = React.forwardRef<
  HTMLButtonElement,
  React.ButtonHTMLAttributes<HTMLButtonElement> & { variant?: Variant; size?: Size }
>(({ className, variant = 'default', size = 'md', ...props }, ref) => (
  <button
    ref={ref}
    className={cn(
      'inline-flex items-center rounded font-ui disabled:opacity-40 disabled:pointer-events-none select-none',
      variantClass[variant],
      sizeClass[size],
      className,
    )}
    {...props}
  />
))
Button.displayName = 'Button'
