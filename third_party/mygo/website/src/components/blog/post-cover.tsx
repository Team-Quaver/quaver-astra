import { cn } from "@/lib/utils"

// The five "!" of MyGO!!!!!, as the wordmark draws them.
const bangs = [
  ["text-bang-1", "-rotate-9"],
  ["text-bang-2", "rotate-6"],
  ["text-bang-3", "-rotate-4"],
  ["text-bang-4", "rotate-8"],
  ["text-bang-5", "-rotate-6"],
] as const

/**
 * A post's cover: its mark (the front matter's `cover`, else its category)
 * set large on a grid of hairlines, in ink or in the gopher's blue. Drawn,
 * not an image, so it follows the theme and costs nothing to load.
 */
export function PostCover({ mark, tone, className, large }: { mark: string; tone: "ink" | "accent"; className?: string; large?: boolean }) {
  return (
    <div
      aria-hidden="true"
      className={cn(
        "blog-cover relative flex aspect-[16/9] items-end overflow-hidden select-none",
        tone === "accent" ? "blog-cover-accent" : "blog-cover-ink",
        large ? "p-8 sm:p-12" : "p-6 lg:p-8",
        className
      )}
    >
      <span className={cn("relative font-semibold tracking-[-0.04em] whitespace-nowrap", large ? "text-[clamp(2.5rem,8vw,6rem)] leading-none" : "text-[clamp(2rem,4vw,3rem)] leading-none")}>
        {mark}
        <span className="ml-0.5 font-extrabold tracking-normal">
          {/* On the blue, white: the members' colors would not read. */}
          {bangs.map(([color, tilt]) => (
            <span key={color} className={cn("inline-block", tilt, tone === "accent" ? "text-white/90" : color)}>
              !
            </span>
          ))}
        </span>
      </span>
    </div>
  )
}
