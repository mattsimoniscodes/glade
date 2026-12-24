trigger L2CnPRun on L2CnP__c (before update, after update) {
    L2Cn.run('P', Trigger.isBefore, Trigger.isInsert ? 'I' : Trigger.isUpdate ? 'U' : 'D', Trigger.old, Trigger.new);
}
