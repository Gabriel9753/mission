export type CaptureKind = 'idea' | 'task'

export interface PendingCapture {
  key: string
  owner: string
  title?: string
  kind: CaptureKind
  body: string
  source: string
  collectionId?: number
  addedAt: number
}

let connection: Promise<IDBDatabase> | undefined

function database() {
  connection ??= new Promise<IDBDatabase>((resolve, reject) => {
    const open = indexedDB.open('mission-capture', 1)
    open.onupgradeneeded = () => {
      const queue = open.result.createObjectStore('queue', { keyPath: 'key' })
      queue.createIndex('owner', 'owner')
    }
    open.onsuccess = () => {
      const db = open.result
      db.onversionchange = () => { db.close(); connection = undefined }
      resolve(db)
    }
    open.onerror = () => reject(open.error)
  }).catch(error => { connection = undefined; throw error })
  return connection
}

async function access<T>(mode: IDBTransactionMode, action: (queue: IDBObjectStore) => IDBRequest<T>) {
  const db = await database()
  return new Promise<T>((resolve, reject) => {
    const transaction = db.transaction('queue', mode)
    const request = action(transaction.objectStore('queue'))
    transaction.oncomplete = () => resolve(request.result)
    transaction.onabort = () => reject(transaction.error ?? request.error)
  })
}

export const pendingFor = (owner: string) => access<PendingCapture[]>('readonly', queue => queue.index('owner').getAll(owner))
export const queueCapture = (entry: PendingCapture) => access('readwrite', queue => queue.put(entry))
export const removeCapture = (key: string) => access('readwrite', queue => queue.delete(key))
