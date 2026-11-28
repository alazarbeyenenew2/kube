import ReactMarkdown from 'react-markdown'
import remarkGfm from 'remark-gfm'

/**
 * Renders lesson Markdown. react-markdown never renders raw HTML (we don't
 * enable rehype-raw), so content from admins cannot inject scripts. Links are
 * restricted to http(s) and relative URLs.
 */
export function Markdown({ children, className = '' }: { children: string; className?: string }) {
  return (
    <div className={`prose-lab ${className}`}>
      <ReactMarkdown
        remarkPlugins={[remarkGfm]}
        urlTransform={(url) => (/^(https?:|\/|#)/i.test(url) ? url : '')}
        components={{
          a: ({ href, children }) => (
            <a href={href} target={href?.startsWith('http') ? '_blank' : undefined} rel="noreferrer noopener">{children}</a>
          ),
        }}
      >
        {children}
      </ReactMarkdown>
    </div>
  )
}
