// motion 的动效特性按需加载：壳层只保留 m / LazyMotion / AnimatePresence（约 8KB gzip），
// 第一次真正需要动画（吸底保存条出现、调试台追踪卡展开）时再取这一包
export { domAnimation } from 'motion/react'
