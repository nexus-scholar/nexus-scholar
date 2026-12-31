for(const widget of document.querySelectorAll('.experiment')){
 const ar=widget.closest('figure').lang==='ar', t=(a,b)=>ar?b:a
 const boxes=[...widget.querySelectorAll('input')], all=[...widget.querySelectorAll('[data-members]')]
 const labels=t(['kept','added','dropped','off both routes'],['المشتركة بين المسارين','المضافة','المحذوفة','خارج المسارين'])
 const report=widget.querySelector('.report'), lesson=widget.querySelector('.lesson'), intro=lesson.textContent
 function update(){
   const picked=boxes.filter(b=>b.checked).map(b=>b.value)
   const n=picked.length
   const misses=[]
   for(let j=0;j<all.length;j++){
    const g=all[j],none=![...g.dataset.members].some(k=>picked.includes(k))
    if(none)misses.push(labels[j]+' ('+g.dataset.members.length+')')
    g.classList.toggle('missing',none)
   }
   for(const b of boxes)b.disabled=n===4&&!b.checked
   const count=4-misses.length
   report.querySelector('strong').textContent=t(n+' of 4 checks · '+count+' of 4 groups','الزيارات '+n+' من 4 · الفئات '+count+' من 4')
   const start=['A','E','C','I'].every(k=>picked.includes(k))
   report.querySelector('p').textContent=start?t('No checks in the five fields that both routes skip.','لم يختر الفريق أيًّا من الحقول الخمسة التي أغفلها المساران.'):misses.length?t('Groups with no checks · ','فئات لم تشملها الزيارات · ')+misses.join(t(', ','، ')):t('All four groups have a check. The sample alone cannot tell us which route works better.','شملت الزيارات الفئات الأربع. لا تكفي هذه العينة وحدها للحكم على أي المسارين أفضل.')
   lesson.textContent=start?intro:t('A check in each group still gives little information about how common a problem is.','زيارة حقل واحد من كل فئة لا تكفي لتقدير مدى انتشار المشكلة بدقة.')
   report.classList.toggle('full',count===4)
    }
 widget.addEventListener('change',update)
 update()
 widget.classList.add('enabled')
}
