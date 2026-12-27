// Launch the installed app normally. Keep only the HE handler's outbound
// lighting reports, never its general console, incoming events or key input.
import { spawn } from 'node:child_process';
import { createInterface } from 'node:readline';
import { appendFileSync, mkdirSync, writeFileSync } from 'node:fs';
import { join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const out = fileURLToPath(new URL('../../test-output/',import.meta.url));
mkdirSync(out,{recursive:true});
const file = join(out,'core-lighting-'+Date.now()+'.log');
writeFileSync(file,'',{flag:'wx'});
const dir=resolve(process.env['ProgramFiles(x86)'],'Glorious CORE');
const child=spawn(join(dir,'Glorious Core.exe'),[],{cwd:dir,stdio:['ignore','pipe','pipe']});
child.on('spawn',()=>console.log('CORE PID',child.pid,'Lighting log',file));
child.on('error',err=>console.error(err.message));
child.on('close',code=>console.log('CORE closed',code));
const mark=msg=>{
    const line= new Date().toISOString()+' '+msg;
    console.log(line);
    appendFileSync(file,line+'\n');
};
let ready=false, count=0, lighting=false;
for(const stream of [child.stdout,child.stderr]){
    createInterface({input:stream,crlfDelay:Infinity}).on('line',line=>{
        if (!ready) { ready=true;mark('Console connected'); }
        const match=line.match(/GMMK 3 PRO HE\s+SendReportToDevice\s+(\S+)\s+((?:[a-f0-9]{2}\s+)+[a-f0-9]{2})/i);
        if (match) {
            const bytes=match[2].toLowerCase().split(/\s+/);
            const op=bytes[1];
            lighting=bytes[0]==='00'&&['07','08','0c','51'].includes(op);
            if (lighting) {
                mark('SendReportToDevice '+(/^\d+$/.test(match[1])?match[1]:'device')+' '+bytes.join(' '));
            } else if (count<10 || !['83','f7'].includes(op)) {
                mark('Other outgoing opcode '+op+' ('+bytes.length+' bytes)');
            }
            count++;
        } else if(lighting && /GMMK 3 PRO HE\s+(Report sent|Failed to send report)/i.test(line)) {
            mark(/Failed/i.test(line)?'Lighting send failed':'Lighting sent');
            lighting=false;
        }
    });
}
