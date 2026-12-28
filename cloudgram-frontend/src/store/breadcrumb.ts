import { defineStore } from 'pinia'
import type { BreadcrumbItem } from '@/types/breadcrumb'
import type { FileItem } from '@/types'

function createRootCrumb(): BreadcrumbItem {
  return {
    id: '',
    name: '根目录',
    root: true,
  }
}

export const useBreadcrumbStore = defineStore('breadcrumb', {
  state: () => ({
    crumbs: [createRootCrumb()] as BreadcrumbItem[],
  }),

  getters: {
    currentId: (state) => state.crumbs[state.crumbs.length - 1]?.id ?? '',
    currentName: (state) => state.crumbs[state.crumbs.length - 1]?.name ?? '根目录',
    displayCrumbs: (state) => state.crumbs.slice(1),
  },

  actions: {
    resetCrumbs() {
      this.crumbs = [createRootCrumb()]
    },
    /** 使用目录链（不含根目录）重建面包屑，用于刷新 / 深链恢复 */
    setCrumbs(items: BreadcrumbItem[]) {
      this.crumbs = [createRootCrumb(), ...items]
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
