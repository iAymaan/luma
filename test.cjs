/* Run after build.cmd with Node.js 18+ on Windows. No packages required. */
const { spawn } = require('node:child_process')
const { once } = require('node:events')
const assert = require('node:assert/strict')
const fs = require('node:fs')
const path = require('node:path')
const { setTimeout: wait } = require('node:timers/promises')
const dir = fs.mkdtempSync(path.join(require('node:os').tmpdir(),'luma-test-'))
const file = name => path.join(dir,name)
const child = spawn(path.join(__dirname,'Luma.exe'),[dir],{
  env:{...process.env,LUMA_NO_BROWSER:'1'}
})
async function main(){
  const [message] = await once(child.stdout,'data')
  const url = new URL(message.toString().match(/http:\/\/127\.0\.0\.1:\d+/)[0])
  const html = await (await fetch(url)).text()
  const token = html.match(/'X-Luma':'([a-f0-9]{32})'/)[1]
  const request = (body,origin=url.origin) => fetch(new URL('/query',url),{
    method:'POST',headers:{Origin:origin,'X-Luma':token},
    body:encodeURIComponent(JSON.stringify(body))
  })
  const query = async body => (await request(body)).json()
  async function expectCount(q,n){
    for(let i=0;i<60;i++){
      if((await query({q})).total===n)return
      await wait(200)
    }
    assert.fail('Timeout waiting for '+q+' count '+n)
  }
  await assert.rejects(request({},'https://example.org'))
  fs.writeFileSync(file('فاتورة مارس.PDF'),'sample')
  await expectCount('فاتورة',1)
  assert.equal((await query({q:'مارس فاتورة',ext:'pdf',min:6})).total,1)
  assert.equal((await query({q:'مارس',ext:'jpg'})).total,0)
  assert.equal((await query({q:'مارس',min:7})).total,0)
  fs.renameSync(file('فاتورة مارس.PDF'),file('alpha.txt'))
  await expectCount('alpha.txt',1)
  await expectCount('فاتورة',0)
  fs.unlinkSync(file('alpha.txt'))
  await expectCount('alpha.txt',0)
  fs.mkdirSync(file('folder-a'))
  fs.writeFileSync(file('folder-a/notes.md'),'hello')
  await expectCount('folder-a notes.md',1)
  await query({action:'refresh'})
  await expectCount('folder-a notes.md',1)
  console.log('Passed origin, Arabic, filters, create, rename, delete, subtree and refresh checks.')
}
main().catch(err=>{console.error(err);process.exitCode=1}).finally(async()=>{
  child.kill()
  if(child.exitCode===null&&child.signalCode===null)await once(child,'exit')
  fs.rmSync(dir,{recursive:true,force:true})
})
