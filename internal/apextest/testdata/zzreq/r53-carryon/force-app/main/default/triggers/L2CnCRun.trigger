trigger L2CnCRun on L2CnC__c (before insert, before update, before delete, after insert, after update, after delete) {
    L2Cn.run('C', Trigger.isBefore, Trigger.isInsert ? 'I' : Trigger.isUpdate ? 'U' : 'D', Trigger.old, Trigger.new);
}
