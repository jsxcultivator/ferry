import * as SwitchPrimitive from '@radix-ui/react-switch'
import { cn } from '@/lib/utils'

export function Switch({ className, ...props }: React.ComponentProps<typeof SwitchPrimitive.Root>) {
  return (
    <SwitchPrimitive.Root
      className={cn(
        'relative h-4 w-7 rounded-full bg-well transition-colors data-[state=checked]:bg-signal',
        className,
      )}
      {...props}
    >
      <SwitchPrimitive.Thumb className="block h-3 w-3 translate-x-0.5 rounded-full bg-paper shadow transition-transform duration-150 data-[state=checked]:translate-x-[14px]" />
    </SwitchPrimitive.Root>
  )
}
