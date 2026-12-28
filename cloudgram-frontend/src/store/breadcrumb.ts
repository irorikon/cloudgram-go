import { defineStore } from 'pinia'
import type { BreadcrumbItem } from '@/types/breadcrumb'
import type { FileItem } from '@/types'

function createRootCrumb(name: string): BreadcrumbItem {
  return {
    id: '',
    name,
    root: true,
  }
}

export const useBreadcrumbStore = defineStore('breadcrumb', {
  state: () => ({
    /** 根节点文案：管理端为「根目录」，访客模式为「访客目录」 */
    rootName: '根目录',
    crumbs: [createRootCrumb('根目录')] as BreadcrumbItem[],
  }),

  getters: {
    currentId: (state) => state.crumbs[state.crumbs.length - 1]?.id ?? '',
    currentName: (state) => state.crumbs[state.crumbs.length - 1]?.name ?? state.rootName,
    displayCrumbs: (state) => state.crumbs.slice(1),
  },

  actions: {
    resetCrumbs() {
      this.crumbs = [createRootCrumb(this.rootName)]
    },
    /** 设置根节点文案（访客模式下用于说明可浏览范围） */
    setRootName(name: string) {
      this.rootName = name
      const root = this.crumbs[0]
      if (root?.root) {
        root.name = name
      }
    },
    /** 使用目录链（不含根目录）重建面包屑，用于刷新 / 深链恢复 */
    setCrumbs(items: BreadcrumbItem[]) {
      this.crumbs = [createRootCrumb(this.rootName), ...items]
    },
    /** 进入某个文件夹 */
    enterFolder(file: FileItem) {
      if (!file.is_dir) {
        return
      }
      this.crumbs.push({ id: file.id, name: file.name })
    },
    /** 点击面包屑导航到指定层级 */
    navigateToIndex(index: number) {
      if (index < 0 || index >= this.crumbs.length) {
        return
      }
      this.crumbs = this.crumbs.slice(0, index + 1)
    },
    navigateToId(id: string) {
      const index = this.crumbs.findIndex((crumb) => crumb.id === id)
      if (index !== -1) {
        this.navigateToIndex(index)
      }
    },
    /** 文件夹重命名后同步面包屑名称 */
    renameFolder(id: string, name: string) {
      const target = this.crumbs.find((crumb) => crumb.id === id)
      if (target) {
        target.name = name
      }
    },
  },
})
