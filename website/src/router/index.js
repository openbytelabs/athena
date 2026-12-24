import { createRouter, createWebHistory } from 'vue-router'
import HomeView from '../pages/HomeView.vue'
import DownloadView from '../pages/DownloadView.vue'
import DocsView from '../pages/DocsView.vue'
import LegalView from '../pages/LegalView.vue'

const routes = [
  {
    path: '/',
    name: 'home',
    component: HomeView
  },
  {
    path: '/download',
    name: 'download',
    component: DownloadView
  },
  {
    path: '/docs',
    name: 'docs',
    component: DocsView
  },
  {
    path: '/privacy',
    name: 'privacy',
    component: LegalView,
    props: { initialTab: 'privacy' }
  },
  {
    path: '/terms',
    name: 'terms',
    component: LegalView,
    props: { initialTab: 'terms' }
  },
  {
    path: '/:pathMatch(.*)*',
    redirect: '/'
  }
]

const router = createRouter({
  history: createWebHistory(process.env.BASE_URL),
  routes,
  scrollBehavior(to, from) {
    if (to.hash) {
      return { el: to.hash, top: 80, behavior: from.name ? 'smooth' : 'auto' }
    }
    return { top: 0 }
  }
})

export default router
